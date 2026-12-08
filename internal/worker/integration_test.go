package worker

import (
	"context"
	"encoding/json"
	"github.com/adithya/watchparty/internal/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func integrationWorker(t *testing.T, full bool) *Worker {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set: real PostgreSQL worker checks require isolated *_test database")
	}
	parsed, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(strings.TrimPrefix(parsed.Path, "/"), "_test") {
		t.Fatal("worker integration refuses database without _test suffix")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Migrate(ctx, pool); err != nil {
		pool.Close()
		t.Fatal(err)
	}
	pool.Close()
	cfg := Config{DatabaseURL: dsn, KafkaBrokers: []string{"127.0.0.1:1"}, ClickHouseAddr: "127.0.0.1:1", SMTPAddr: "127.0.0.1:1", EncryptionSecret: "worker-integration-secret"}
	if full {
		for _, key := range []string{"KAFKA_BROKERS", "CLICKHOUSE_ADDR", "SMTP_ADDR"} {
			if os.Getenv(key) == "" {
				t.Fatalf("%s required when RUN_WORKER_INTEGRATION=1", key)
			}
		}
		cfg.KafkaBrokers = strings.Split(os.Getenv("KAFKA_BROKERS"), ",")
		cfg.ClickHouseAddr = os.Getenv("CLICKHOUSE_ADDR")
		cfg.SMTPAddr = os.Getenv("SMTP_ADDR")
	}
	w, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Close)
	return w
}
func testEvent(workers ...*Worker) Event {
	generation := ""
	if len(workers) > 0 {
		generation, _ = workers[0].currentGeneration(context.Background())
	}
	now := time.Now().UTC()
	return Event{Generation: generation, ID: uuid.NewString(), Kind: "party.created", Version: 1, AggregateID: uuid.NewString(), OccurredAt: now, ExpiresAt: now.Add(time.Hour), Payload: json.RawMessage(`{"rosterSize":2}`)}
}

func TestPostgresPerSinkReceiptAndExpiry(t *testing.T) {
	w := integrationWorker(t, false)
	ctx := context.Background()
	e := testEvent(w)
	t.Cleanup(func() { _, _ = testExec(w.pool, ctx, `DELETE FROM consumer_receipts WHERE event_id=$1`, e.ID) })
	for i := 0; i < 2; i++ {
		if err := w.Apply(ctx, "notification", e); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM consumer_receipts WHERE consumer='notification' AND event_id=$1`, e.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate receipt: count=%d error=%v", count, err)
	}
	if err := w.Apply(ctx, "unknown", e); err == nil {
		t.Fatal("unknown sink committed receipt")
	}
	e.ID = uuid.NewString()
	e.ExpiresAt = time.Now().Add(-time.Hour)
	if err := w.Apply(ctx, "notification", e); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM consumer_receipts WHERE event_id=$1`, e.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("expired event created receipt")
	}
}

func TestPostgresExpiryPreservesUsedCooldown(t *testing.T) {
	w := integrationWorker(t, false)
	ctx := context.Background()
	for _, used := range []bool{false, true} {
		account, party := uuid.NewString(), uuid.NewString()
		if _, err := testExec(w.pool, ctx, `INSERT INTO accounts(id,display_name) VALUES($1,'worker-test');WITH stamp AS MATERIALIZED(SELECT app_now() t) INSERT INTO parties(id,creator_id,created_at,expires_at,status,used_at) SELECT $2,$1,t-interval '25 hours',t-interval '1 hour',$3,CASE WHEN $4 THEN t-interval '24 hours' ELSE NULL END FROM stamp;INSERT INTO creator_guards(account_id,party_id,created_at,blocked_until) VALUES($1,$2,app_now()-interval '25 hours',app_now()+interval '6 days')`, account, party, map[bool]string{false: "ACTIVE_UNUSED", true: "ACTIVE_USED"}[used], used); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = testExec(w.pool, ctx, `DELETE FROM outbox_events WHERE aggregate_id=$1;DELETE FROM creator_guards WHERE account_id=$2;DELETE FROM parties WHERE id=$1;DELETE FROM accounts WHERE id=$2`, party, account)
		})
		if err := w.Maintain(ctx); err != nil {
			t.Fatal(err)
		}
		var status string
		var guarded bool
		if err := w.pool.QueryRow(ctx, `SELECT p.status,g.party_id IS NOT NULL FROM parties p JOIN creator_guards g ON g.account_id=p.creator_id WHERE p.id=$1`, party).Scan(&status, &guarded); err != nil {
			t.Fatal(err)
		}
		if status != "EXPIRED" || guarded != used {
			t.Fatalf("used=%t status=%s cooldown=%t", used, status, guarded)
		}
		var events int
		if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE aggregate_id=$1 AND kind='party.expired'`, party).Scan(&events); err != nil || events != 1 {
			t.Fatalf("terminal event count=%d error=%v", events, err)
		}
		if err := w.Maintain(ctx); err != nil {
			t.Fatal(err)
		}
		if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE aggregate_id=$1 AND kind='party.expired'`, party).Scan(&events); err != nil || events != 1 {
			t.Fatal("expiry replay duplicated terminal effect")
		}
	}
}

func TestIntegrationKafkaClickHouseAndNotificationRetry(t *testing.T) {
	if os.Getenv("RUN_WORKER_INTEGRATION") != "1" {
		t.Skip("RUN_WORKER_INTEGRATION=1 required for Kafka/ClickHouse/Mailpit checks")
	}
	w := integrationWorker(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	e := testEvent(w)
	if _, err := testExec(w.pool, ctx, `INSERT INTO outbox_events(event_id,kind,schema_version,aggregate_id,occurred_at,expires_at,payload) VALUES($1,$2,$3,$4,$5,$6,$7)`, e.ID, e.Kind, e.Version, e.AggregateID, e.OccurredAt, e.ExpiresAt, e.Payload); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testExec(w.pool, context.Background(), `DELETE FROM consumer_receipts WHERE event_id=$1;DELETE FROM analytics_events WHERE event_id=$1;DELETE FROM outbox_events WHERE event_id=$1`, e.ID)
	})
	for i := 0; i < 2; i++ {
		if err := w.PublishBatch(ctx); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err := testExec(w.pool, ctx, `UPDATE outbox_events SET delivered_at=NULL WHERE event_id=$1`, e.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	client, err := kgo.NewClient(kgo.SeedBrokers(w.cfg.KafkaBrokers...), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{w.cfg.Topic: {0: kgo.NewOffset().AtStart()}}))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	seen := 0
	for seen < 2 && ctx.Err() == nil {
		fetches := client.PollRecords(ctx, 100)
		for _, record := range fetches.Records() {
			var got Event
			if json.Unmarshal(record.Value, &got) == nil && got.ID == e.ID {
				seen++
				if err = w.Apply(ctx, "analytics", got); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if seen != 2 {
		t.Fatalf("Kafka replay copies=%d", seen)
	}
	var count uint64
	if err = w.analytics.QueryRow(ctx, `SELECT count() FROM watchparty.events FINAL WHERE event_id=toUUID(?)`, e.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("deduped ClickHouse count=%d error=%v", count, err)
	}
	delivery, challenge := uuid.NewString(), uuid.NewString()
	recipient, _ := db.EncryptNotification([]byte("worker@example.test"), w.cfg.EncryptionSecret)
	payload, _ := db.EncryptNotification([]byte(`{"subject":"Worker test","body":"synthetic verification"}`), w.cfg.EncryptionSecret)
	if _, err = testExec(w.pool, ctx, `INSERT INTO auth_challenges(id,email_key,email_ciphertext,code_hash,expires_at) VALUES($1,$2,$3,'test',app_now()+interval '10 minutes');INSERT INTO notification_deliveries(id,kind,challenge_id,recipient_ciphertext,secret_payload_ciphertext,expires_at) VALUES($4,'VERIFICATION',$1,$3,$5,app_now()+interval '10 minutes')`, challenge, challenge, recipient, delivery, payload); err != nil {
		t.Fatal(err)
	}
	notify := testEvent(w)
	notify.Kind = "notification.requested"
	notify.Payload = json.RawMessage(`{"deliveryId":"` + delivery + `"}`)
	t.Cleanup(func() {
		_, _ = testExec(w.pool, context.Background(), `DELETE FROM consumer_receipts WHERE event_id=$1;DELETE FROM notification_deliveries WHERE id=$2;DELETE FROM auth_challenges WHERE id=$3`, notify.ID, delivery, challenge)
	})
	smtp := w.cfg.SMTPAddr
	w.cfg.SMTPAddr = "127.0.0.1:1"
	if err = w.Apply(ctx, "notification", notify); err == nil {
		t.Fatal("SMTP failure acknowledged")
	}
	w.cfg.SMTPAddr = smtp
	if _, err = testExec(w.pool, ctx, `UPDATE notification_deliveries SET next_attempt_at=app_now() WHERE id=$1`, delivery); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = w.Apply(ctx, "notification", notify); err != nil {
			t.Fatal(err)
		}
	}
	var delivered bool
	var attempts, secrets int
	if err = w.pool.QueryRow(ctx, `SELECT delivered_at IS NOT NULL,attempts,octet_length(secret_payload_ciphertext)+octet_length(recipient_ciphertext) FROM notification_deliveries WHERE id=$1`, delivery).Scan(&delivered, &attempts, &secrets); err != nil {
		t.Fatal(err)
	}
	if !delivered || attempts != 2 || secrets != 0 {
		t.Fatalf("delivered=%t attempts=%d remaining secret bytes=%d", delivered, attempts, secrets)
	}
}

func testExec(pool *pgxpool.Pool, ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return pool.Exec(ctx, sql, append([]any{pgx.QueryExecModeSimpleProtocol}, args...)...)
}
