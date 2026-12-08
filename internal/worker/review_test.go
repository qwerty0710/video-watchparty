package worker

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"github.com/adithya/watchparty/internal/db"
	"github.com/google/uuid"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testSMTP(t *testing.T, reject bool) (string, *atomic.Int64) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	messages := &atomic.Int64{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				fmt.Fprint(conn, "220 local.test ESMTP\r\n")
				scanner := bufio.NewScanner(conn)
				data := false
				for scanner.Scan() {
					line := scanner.Text()
					if data {
						if line == "." {
							data = false
							messages.Add(1)
							fmt.Fprint(conn, "250 accepted\r\n")
						}
						continue
					}
					switch {
					case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
						fmt.Fprint(conn, "250 local.test\r\n")
					case strings.HasPrefix(line, "RCPT") && reject:
						fmt.Fprint(conn, "550 synthetic rejection\r\n")
					case line == "DATA":
						data = true
						fmt.Fprint(conn, "354 send message\r\n")
					case line == "QUIT":
						fmt.Fprint(conn, "221 bye\r\n")
						return
					default:
						fmt.Fprint(conn, "250 ok\r\n")
					}
				}
			}()
		}
	}()
	return listener.Addr().String(), messages
}
func notificationFixture(t *testing.T, w *Worker, recipient string, invalidCipher bool) (Event, string) {
	t.Helper()
	ctx := context.Background()
	delivery, challenge := uuid.NewString(), uuid.NewString()
	emailCipher, err := db.EncryptNotification([]byte(recipient), w.cfg.EncryptionSecret)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := db.EncryptNotification([]byte(`{"subject":"Synthetic","body":"test"}`), w.cfg.EncryptionSecret)
	if err != nil {
		t.Fatal(err)
	}
	if invalidCipher {
		payload = []byte("invalid")
	}
	if _, err = testExec(w.pool, ctx, `INSERT INTO auth_challenges(id,email_key,email_ciphertext,code_hash,expires_at) VALUES($1,$1::text,$2,'synthetic',app_now()+interval '10 minutes');INSERT INTO notification_deliveries(id,kind,challenge_id,recipient_ciphertext,secret_payload_ciphertext,expires_at) VALUES($3,'VERIFICATION',$1,$2,$4,app_now()+interval '10 minutes')`, challenge, emailCipher, delivery, payload); err != nil {
		t.Fatal(err)
	}
	e := testEvent(w)
	e.Kind = "notification.requested"
	var generationErr error
	e.Generation, generationErr = w.currentGeneration(ctx)
	if generationErr != nil {
		t.Fatal(generationErr)
	}
	e.Payload = json.RawMessage(`{"deliveryId":"` + delivery + `"}`)
	if err = w.pool.QueryRow(ctx, `SELECT app_now()`).Scan(&e.OccurredAt); err != nil {
		t.Fatal(err)
	}
	e.ExpiresAt = e.OccurredAt.Add(time.Hour)
	t.Cleanup(func() {
		_, _ = testExec(w.pool, ctx, `DELETE FROM consumer_receipts WHERE event_id=$1;DELETE FROM notification_failures WHERE delivery_id=$2;DELETE FROM notification_deliveries WHERE id=$2;DELETE FROM auth_challenges WHERE id=$3`, e.ID, delivery, challenge)
	})
	return e, delivery
}
func TestPostgresPermanentNotificationDoesNotBlockNextDelivery(t *testing.T) {
	w := integrationWorker(t, false)
	w.cfg.SMTPAddr, _ = testSMTP(t, false)
	ctx := context.Background()
	bad, id := notificationFixture(t, w, "broken@ordinary.invalid", true)
	if err := w.Apply(ctx, "notification", bad); err != nil {
		t.Fatalf("permanent delivery poisoned consumer: %v", err)
	}
	var failures, receipt, secrets int
	if err := w.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM notification_failures WHERE delivery_id=$1),(SELECT count(*) FROM consumer_receipts WHERE event_id=$2),octet_length(recipient_ciphertext)+octet_length(secret_payload_ciphertext) FROM notification_deliveries WHERE id=$1`, id, bad.ID).Scan(&failures, &receipt, &secrets); err != nil {
		t.Fatal(err)
	}
	if failures != 1 || receipt != 1 || secrets != 0 {
		t.Fatalf("failure=%d receipt=%d remainingsecret=%d", failures, receipt, secrets)
	}
	good, goodID := notificationFixture(t, w, "reader@ordinary.invalid", false)
	if err := w.Apply(ctx, "notification", good); err != nil {
		t.Fatalf("later recipient blocked: %v", err)
	}
	var delivered bool
	if err := w.pool.QueryRow(ctx, `SELECT delivered_at IS NOT NULL FROM notification_deliveries WHERE id=$1`, goodID).Scan(&delivered); err != nil || !delivered {
		t.Fatal("ordinary address not delivered", err)
	}
}
func TestPostgresSMTPPermanentRejectionIsTerminal(t *testing.T) {
	w := integrationWorker(t, false)
	w.cfg.SMTPAddr, _ = testSMTP(t, true)
	e, id := notificationFixture(t, w, "reject@ordinary.invalid", false)
	if err := w.Apply(context.Background(), "notification", e); err != nil {
		t.Fatalf("SMTP550 poisoned consumer: %v", err)
	}
	var count int
	if err := w.pool.QueryRow(context.Background(), `SELECT count(*) FROM notification_failures WHERE delivery_id=$1 AND reason='SMTP permanent rejection'`, id).Scan(&count); err != nil || count != 1 {
		t.Fatal("permanent SMTP rejection not recorded", err)
	}
}
func TestPostgresReissuedInvitationSuppressesOldNotification(t *testing.T) {
	w := integrationWorker(t, false)
	addr, messages := testSMTP(t, false)
	w.cfg.SMTPAddr = addr
	ctx := context.Background()
	account, party, invitation, delivery := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	recipient, _ := db.EncryptNotification([]byte("invite@ordinary.invalid"), w.cfg.EncryptionSecret)
	payload, _ := db.EncryptNotification([]byte(`{"subject":"Old invitation","body":"obsolete synthetic token"}`), w.cfg.EncryptionSecret)
	if _, err := testExec(w.pool, ctx, `INSERT INTO accounts(id,display_name) VALUES($1,'notification-test');WITH stamp AS MATERIALIZED(SELECT app_now() t) INSERT INTO parties(id,creator_id,created_at,expires_at,status) SELECT $2,$1,t,t+interval '24 hours','ACTIVE_UNUSED' FROM stamp;INSERT INTO invitations(id,party_id,email_key,email_ciphertext,token_hash,expires_at,version) VALUES($3,$2,$3::text,$5,$3::text,app_now()+interval '1 hour',2);INSERT INTO notification_deliveries(id,kind,invitation_id,recipient_ciphertext,secret_payload_ciphertext,expires_at,version) VALUES($4,'INVITATION',$3,$5,$6,app_now()+interval '1 hour',1)`, account, party, invitation, delivery, recipient, payload); err != nil {
		t.Fatal(err)
	}
	e := testEvent(w)
	e.Kind = "notification.requested"
	var generationErr error
	e.Generation, generationErr = w.currentGeneration(ctx)
	if generationErr != nil {
		t.Fatal(generationErr)
	}
	e.Payload = json.RawMessage(`{"deliveryId":"` + delivery + `"}`)
	if err := w.pool.QueryRow(ctx, `SELECT app_now()`).Scan(&e.OccurredAt); err != nil {
		t.Fatal(err)
	}
	e.ExpiresAt = e.OccurredAt.Add(time.Hour)
	t.Cleanup(func() {
		_, _ = testExec(w.pool, ctx, `DELETE FROM consumer_receipts WHERE event_id=$1;DELETE FROM notification_failures WHERE delivery_id=$2;DELETE FROM notification_deliveries WHERE id=$2;DELETE FROM invitations WHERE id=$3;DELETE FROM parties WHERE id=$4;DELETE FROM accounts WHERE id=$5`, e.ID, delivery, invitation, party, account)
	})
	if err := w.Apply(ctx, "notification", e); err != nil {
		t.Fatal(err)
	}
	if messages.Load() != 0 {
		t.Fatal("obsolete invitation link was sent")
	}
	var secrets int
	if err := w.pool.QueryRow(ctx, `SELECT octet_length(recipient_ciphertext)+octet_length(secret_payload_ciphertext) FROM notification_deliveries WHERE id=$1`, delivery).Scan(&secrets); err != nil || secrets != 0 {
		t.Fatal("obsolete secret retained", err)
	}
}
func TestPostgresRetentionErasesTerminalPartyButPreservesAccount(t *testing.T) {
	w := integrationWorker(t, false)
	ctx := context.Background()
	account, party := uuid.NewString(), uuid.NewString()
	if _, err := testExec(w.pool, ctx, `INSERT INTO accounts(id,display_name) VALUES($1,'retention-test');WITH stamp AS MATERIALIZED(SELECT app_now()-interval '32 days' t) INSERT INTO parties(id,creator_id,created_at,expires_at,status,ended_at) SELECT $2,$1,t,t+interval '24 hours','EXPIRED',t+interval '24 hours' FROM stamp;INSERT INTO playback_states(party_id,anchored_at,authority_valid_until) VALUES($2,app_now()-interval '31 days',app_now()-interval '31 days')`, account, party); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testExec(w.pool, ctx, `DELETE FROM playback_states WHERE party_id=$1;DELETE FROM parties WHERE id=$1;DELETE FROM accounts WHERE id=$2`, party, account)
	})
	if err := w.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	var parties, accounts int
	if err := w.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM parties WHERE id=$1),(SELECT count(*) FROM accounts WHERE id=$2)`, party, account).Scan(&parties, &accounts); err != nil {
		t.Fatal(err)
	}
	if parties != 0 || accounts != 1 {
		t.Fatalf("retained terminalparties=%d platformaccounts=%d", parties, accounts)
	}
}

func TestPostgresTransientSMTPFailureRemainsRetryable(t *testing.T) {
	w := integrationWorker(t, false)
	ctx := context.Background()
	event, id := notificationFixture(t, w, "retry@ordinary.invalid", false)
	if err := w.Apply(ctx, "notification", event); err == nil {
		t.Fatal("transient SMTP outage acknowledged")
	}
	var receipt, failures, bytes, attempts int
	if err := w.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM consumer_receipts WHERE event_id=$2),(SELECT count(*) FROM notification_failures WHERE delivery_id=$1),octet_length(recipient_ciphertext)+octet_length(secret_payload_ciphertext),attempts FROM notification_deliveries WHERE id=$1`, id, event.ID).Scan(&receipt, &failures, &bytes, &attempts); err != nil {
		t.Fatal(err)
	}
	if receipt != 0 || failures != 0 || bytes == 0 || attempts != 1 {
		t.Fatalf("retry state receipt=%d failures=%d bytes=%d attempts=%d", receipt, failures, bytes, attempts)
	}
}
func TestPostgresPartyCreatorErasedAtCollectionDeadline(t *testing.T) {
	w := integrationWorker(t, false)
	ctx := context.Background()
	account, party := uuid.NewString(), uuid.NewString()
	if _, err := testExec(w.pool, ctx, `INSERT INTO accounts(id,display_name) VALUES($1,'privacy-test');WITH stamp AS MATERIALIZED(SELECT app_now()-interval '30 days 1 minute' t) INSERT INTO parties(id,creator_id,created_at,expires_at,status,ended_at) SELECT $2,$1,t,t+interval '24 hours','EXPIRED',t+interval '24 hours' FROM stamp;INSERT INTO playback_states(party_id,anchored_at,authority_valid_until) VALUES($2,app_now()-interval '29 days',app_now()-interval '29 days')`, account, party); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testExec(w.pool, ctx, `DELETE FROM playback_states WHERE party_id=$1;DELETE FROM parties WHERE id=$1;DELETE FROM accounts WHERE id=$2`, party, account)
	})
	if err := w.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	var anonymous bool
	var states int
	if err := w.pool.QueryRow(ctx, `SELECT creator_id IS NULL,(SELECT count(*) FROM playback_states WHERE party_id=$1) FROM parties WHERE id=$1`, party).Scan(&anonymous, &states); err != nil {
		t.Fatal(err)
	}
	if !anonymous || states != 0 {
		t.Fatal("party creator/state retained past30days after collection")
	}
}
func TestIntegrationAnalyticsPruneUsesDomainClock(t *testing.T) {
	if os.Getenv("RUN_WORKER_INTEGRATION") != "1" {
		t.Skip("RUN_WORKER_INTEGRATION=1 required for real ClickHouse domain-clock deletion")
	}
	w := integrationWorker(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	id := uuid.NewString()
	now := time.Now().UTC()
	generation, err := w.currentGeneration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.analytics.Exec(ctx, `INSERT INTO watchparty.events(event_id,kind,occurred_at,expires_at,account_key,party_key,payload,version,demo_generation) VALUES(?,'retention.test',?,?,'','','{}',1,?)`, id, now, now.Add(time.Hour), generation); err != nil {
		t.Fatal(err)
	}
	var before uint64
	if err = w.analytics.QueryRow(ctx, `SELECT count() FROM watchparty.events WHERE event_id=toUUID(?)`, id).Scan(&before); err != nil || before != 1 {
		t.Fatal("future expiry fixture absent before domain advance", err)
	}
	if err = w.PruneAnalytics(ctx, now.Add(2*time.Hour), generation); err != nil {
		t.Fatal(err)
	}
	var after uint64
	if err = w.analytics.QueryRow(ctx, `SELECT count() FROM watchparty.events WHERE event_id=toUUID(?)`, id).Scan(&after); err != nil || after != 0 {
		t.Fatal("domain expired analytics still physically retained", err)
	}
}

func TestPostgresAnalyticsClockCapturesGenerationAndOffsetTogether(t *testing.T) {
	w := integrationWorker(t, false)
	ctx := context.Background()
	captured, err := captureAnalyticsClock(ctx, w.pool)
	if err != nil {
		t.Fatal(err)
	}
	current, err := w.currentGeneration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if captured.Generation == "" || captured.Generation != current {
		t.Fatal("captured clock lost scenario generation")
	}
	expected := time.Now().Add(time.Duration(captured.OffsetMS) * time.Millisecond)
	if difference := captured.Now.Sub(expected); difference < -time.Second || difference > time.Second {
		t.Fatalf("captured domain clock disagrees with its offset: %v", difference)
	}
}
func TestIntegrationAnalyticsOldCleanupPreservesNewGeneration(t *testing.T) {
	if os.Getenv("RUN_WORKER_INTEGRATION") != "1" {
		t.Skip("RUN_WORKER_INTEGRATION=1 required for real ClickHouse generation-isolated deletion")
	}
	w := integrationWorker(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	oldGeneration, newGeneration := uuid.NewString(), uuid.NewString()
	oldEvent, newEvent := uuid.NewString(), uuid.NewString()
	now := time.Now().UTC()
	for _, row := range []struct{ id, generation string }{{oldEvent, oldGeneration}, {newEvent, newGeneration}} {
		if err := w.analytics.Exec(ctx, `INSERT INTO watchparty.events(event_id,kind,occurred_at,expires_at,account_key,party_key,payload,version,demo_generation) VALUES(?,'retention.generation.test',?,?,'','','{}',1,?)`, row.id, now, now.Add(time.Hour), row.generation); err != nil {
			t.Fatal(err)
		}
	}
	// An advanced clock captured in A must not expire B after a scenario reset.
	if err := w.PruneAnalytics(ctx, now.Add(90*24*time.Hour), oldGeneration); err != nil {
		t.Fatal(err)
	}
	var oldCount, newCount uint64
	if err := w.analytics.QueryRow(ctx, `SELECT countIf(event_id=toUUID(?)),countIf(event_id=toUUID(?)) FROM watchparty.events WHERE event_id IN(toUUID(?),toUUID(?))`, oldEvent, newEvent, oldEvent, newEvent).Scan(&oldCount, &newCount); err != nil {
		t.Fatal(err)
	}
	if oldCount != 0 || newCount != 1 {
		t.Fatalf("oldgeneration=%d newgeneration=%d after stale cleanup", oldCount, newCount)
	}
	if err := w.PruneAnalytics(ctx, now.Add(2*time.Hour), newGeneration); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresStaleExpiryCandidateCannotMutateNewScenario(t *testing.T) {
	w := integrationWorker(t, false)
	ctx := context.Background()
	account, party, session := uuid.NewString(), uuid.NewString(), uuid.NewString()
	oldGeneration := uuid.NewString()
	current, err := w.currentGeneration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if current == oldGeneration {
		t.Fatal("fixture generations collided")
	}
	if _, err = testExec(w.pool, ctx, `INSERT INTO accounts(id,display_name) VALUES($1,'new-scenario-host');WITH stamp AS MATERIALIZED(SELECT app_now() t) INSERT INTO parties(id,creator_id,created_at,expires_at,status,used_at) SELECT $2,$1,t,t+interval '24 hours','ACTIVE_USED',t FROM stamp;INSERT INTO creator_guards(account_id,party_id,created_at,blocked_until) VALUES($1,$2,app_now(),app_now()+interval '7 days');INSERT INTO playback_states(party_id,content_id,state,anchored_at,authority_valid_until) VALUES($2,'sample-vod-1','PLAYING',app_now(),app_now()+interval '5 seconds');INSERT INTO memberships(party_id,account_id,role,admitted_at) VALUES($2,$1,'HOST',app_now());INSERT INTO device_leases(party_id,account_id,device_session_id,valid_until) VALUES($2,$1,'new-scenario-device',app_now()+interval '5 seconds');INSERT INTO playback_sessions(id,party_id,account_id,device_session_id,device_epoch,connection_generation,host_epoch,content_id,content_revision,billing_class,entitlement_version,started_at) VALUES($3,$2,$1,'new-scenario-device',1,1,1,'sample-vod-1',1,'PREMIUM',1,app_now())`, account, party, session); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testExec(w.pool, ctx, `DELETE FROM playback_sessions WHERE id=$1;DELETE FROM device_leases WHERE party_id=$2;DELETE FROM memberships WHERE party_id=$2;DELETE FROM playback_states WHERE party_id=$2;DELETE FROM creator_guards WHERE account_id=$3;DELETE FROM parties WHERE id=$2;DELETE FROM accounts WHERE id=$3`, session, party, account)
	})
	// The old snapshot names the same deterministic party/account IDs now belonging to a fresh scenario.
	if err = w.expireCandidate(ctx, party, account, oldGeneration); err != nil {
		t.Fatal(err)
	}
	var playing, open, guarded bool
	if err = w.pool.QueryRow(ctx, `SELECT (SELECT state='PLAYING' FROM playback_states WHERE party_id=$1),(SELECT ended_at IS NULL FROM playback_sessions WHERE id=$2),(SELECT party_id=$1::uuid FROM creator_guards WHERE account_id=$3)`, party, session, account).Scan(&playing, &open, &guarded); err != nil {
		t.Fatal(err)
	}
	if !playing || !open || !guarded {
		t.Fatalf("staleexpiry mutated newscenario playing=%t open=%t guarded=%t", playing, open, guarded)
	}
}
