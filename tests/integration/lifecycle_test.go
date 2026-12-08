package integration

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adithya/watchparty/internal/core"
	"github.com/adithya/watchparty/internal/db"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const secret = "integration-secret-012345678901234567890"

type object = map[string]any
type harness struct {
	pool    *pgxpool.Pool
	handler http.Handler
}
type actor struct{ id, email, token string }

func testHash(purpose, value string) string {
	m := hmac.New(sha256.New, []byte(secret+":"+purpose))
	_, _ = m.Write([]byte(value))
	return hex.EncodeToString(m.Sum(nil))
}
func newHarness(t *testing.T) *harness {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL required for real PostgreSQL integration tests")
	}
	parsed, err := url.Parse(dsn)
	if err != nil || strings.TrimPrefix(parsed.Path, "/") != "watch_party_test" {
		t.Fatal("integration requires dedicated watch_party_test database")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "wp_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.MaxConns = 24
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, e := admin.Exec(context.Background(), "DROP SCHEMA "+identifier+" CASCADE")
		admin.Close()
		if e != nil {
			t.Error(e)
		}
	})
	if err = db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return &harness{pool, core.New(pool, core.Config{Secret: secret, Origin: "http://localhost:8080", Demo: true, OperatorKey: "integration-operator"}).Handler()}
}
func (h *harness) call(a actor, method, path, key string, body any) (int, object, []*http.Cookie) {
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.RemoteAddr = "127.0.0.1:9999"
	req.Header.Set("Origin", "http://localhost:8080")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Demo-Operator-Key", "integration-operator")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if a.token != "" {
		req.AddCookie(&http.Cookie{Name: "wp_session", Value: a.token})
	}
	recorder := httptest.NewRecorder()
	h.handler.ServeHTTP(recorder, req)
	var data object
	_ = json.Unmarshal(recorder.Body.Bytes(), &data)
	return recorder.Code, data, recorder.Result().Cookies()
}
func (h *harness) actor(t *testing.T, premium bool) actor {
	t.Helper()
	a := actor{uuid.NewString(), uuid.NewString() + "@example.test", uuid.NewString()}
	ctx := context.Background()
	cipher, err := db.EncryptNotification([]byte(a.email), secret)
	if err != nil {
		t.Fatal(err)
	}
	var until any
	if premium {
		until = time.Now().Add(90 * 24 * time.Hour)
	}
	_, err = h.pool.Exec(ctx, `INSERT INTO accounts(id,display_name,premium_until) VALUES($1,'Synthetic fixture',$2)`, a.id, until)
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.pool.Exec(ctx, `INSERT INTO email_identities(account_id,email_key,email_ciphertext,verified_at) VALUES($1,$2,$3,app_now())`, a.id, testHash("email", a.email), cipher)
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.pool.Exec(ctx, `INSERT INTO auth_sessions(account_id,token_hash,expires_at) VALUES($1,$2,app_now()+interval '24 hours')`, a.id, testHash("session", a.token))
	if err != nil {
		t.Fatal(err)
	}
	return a
}
func requireStatus(t *testing.T, status, want int, data object) {
	t.Helper()
	if status != want {
		t.Fatalf("status=%d want=%d response=%v", status, want, data)
	}
}
func (h *harness) create(t *testing.T, host, guest actor) (string, string) {
	t.Helper()
	status, data, _ := h.call(host, "POST", "/api/v1/parties", uuid.NewString(), object{"inviteeEmails": []string{guest.email}, "initialContentId": "sample-vod-1"})
	requireStatus(t, status, 201, data)
	invites := data["invitations"].([]any)
	invite := invites[0].(map[string]any)
	u, err := url.Parse(invite["url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return data["partyId"].(string), strings.TrimPrefix(u.Path, "/invite/")
}
func TestVerifiedChallengeSingleUseAndAttemptsPersist(t *testing.T) {
	h := newHarness(t)
	status, data, _ := h.call(actor{}, "POST", "/api/v1/auth/email/start", "", object{"email": "verified@example.test"})
	requireStatus(t, status, 202, data)
	challenge := data["challengeId"].(string)
	var ciphertext []byte
	if err := h.pool.QueryRow(context.Background(), `SELECT secret_payload_ciphertext FROM notification_deliveries WHERE challenge_id=$1`, challenge).Scan(&ciphertext); err != nil {
		t.Fatal(err)
	}
	plain, err := db.DecryptNotification(ciphertext, secret)
	if err != nil {
		t.Fatal(err)
	}
	code := regexp.MustCompile(`\b[0-9]{6}\b`).FindString(string(plain))
	if code == "" {
		t.Fatal("verification delivery did not contain a code")
	}
	status, data, _ = h.call(actor{}, "POST", "/api/v1/auth/email/verify", "", object{"challengeId": challenge, "code": "invalid"})
	requireStatus(t, status, 401, data)
	var attempts int
	if err = h.pool.QueryRow(context.Background(), `SELECT attempts FROM auth_challenges WHERE id=$1`, challenge).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatalf("attempt not committed %d %v", attempts, err)
	}
	status, data, cookies := h.call(actor{}, "POST", "/api/v1/auth/email/verify", "", object{"challengeId": challenge, "code": code})
	requireStatus(t, status, 200, data)
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatal("session cookie safeguards missing")
	}
	status, data, _ = h.call(actor{}, "POST", "/api/v1/auth/email/verify", "", object{"challengeId": challenge, "code": code})
	requireStatus(t, status, 401, data)
}
func TestPrivateInvitationAndDurableCreationIdempotency(t *testing.T) {
	h := newHarness(t)
	host, guest, outsider := h.actor(t, true), h.actor(t, false), h.actor(t, false)
	body := object{"inviteeEmails": []string{guest.email}, "initialContentId": "sample-vod-1"}
	key := uuid.NewString()
	status, created, _ := h.call(host, "POST", "/api/v1/parties", key, body)
	requireStatus(t, status, 201, created)
	status, retried, _ := h.call(host, "POST", "/api/v1/parties", key, body)
	requireStatus(t, status, 201, retried)
	if created["partyId"] != retried["partyId"] {
		t.Fatal("duplicate party created")
	}
	status, data, _ := h.call(host, "POST", "/api/v1/parties", key, object{"inviteeEmails": []string{outsider.email}})
	requireStatus(t, status, 409, data)
	invitation := created["invitations"].([]any)[0].(map[string]any)
	u, _ := url.Parse(invitation["url"].(string))
	token := strings.TrimPrefix(u.Path, "/invite/")
	status, data, _ = h.call(outsider, "POST", "/api/v1/invitations/redeem", uuid.NewString(), object{"token": token})
	requireStatus(t, status, 404, data)
	status, data, _ = h.call(outsider, "GET", "/api/v1/parties/"+created["partyId"].(string), "", nil)
	requireStatus(t, status, 404, data)
	status, data, _ = h.call(guest, "POST", "/api/v1/invitations/redeem", uuid.NewString(), object{"token": token})
	requireStatus(t, status, 200, data)
	var leaked bool
	if err := h.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM outbox_events WHERE payload::text LIKE $1 UNION ALL SELECT 1 FROM idempotency_keys WHERE result_reference::text LIKE $1)`, "%"+token+"%").Scan(&leaked); err != nil || leaked {
		t.Fatalf("raw token leaked to general records=%v error=%v", leaked, err)
	}
}
func TestAdmissionCleanupSerializesWithoutReleasingUsedCooldown(t *testing.T) {
	h := newHarness(t)
	for iteration := 0; iteration < 100; iteration++ {
		host, guest := h.actor(t, true), h.actor(t, false)
		party, token := h.create(t, host, guest)
		status, data, _ := h.call(guest, "POST", "/api/v1/invitations/redeem", uuid.NewString(), object{"token": token})
		requireStatus(t, status, 200, data)
		var group sync.WaitGroup
		group.Add(2)
		start := make(chan struct{})
		results := make(chan int, 2)
		go func() {
			defer group.Done()
			<-start
			code, _, _ := h.call(host, "POST", "/api/v1/parties/"+party+"/cancel", uuid.NewString(), object{"expectedStatus": "ACTIVE_UNUSED"})
			results <- code
		}()
		go func() {
			defer group.Done()
			<-start
			code, _, _ := h.call(guest, "POST", "/api/v1/parties/"+party+"/admissions", uuid.NewString(), object{"deviceSessionId": "integration-device"})
			results <- code
		}()
		close(start)
		group.Wait()
		close(results)
		for code := range results {
			if code != 200 && code != 409 && code != 410 {
				t.Fatalf("race returned unexpected status %d iteration%d", code, iteration)
			}
		}
		var used bool
		var blocked bool
		var state string
		err := h.pool.QueryRow(context.Background(), `SELECT p.used_at IS NOT NULL,p.status,COALESCE(g.blocked_until>app_now(),false) FROM parties p LEFT JOIN creator_guards g ON g.account_id=p.creator_id WHERE p.id=$1`, party).Scan(&used, &state, &blocked)
		if err != nil {
			t.Fatal(err)
		}
		if used && !blocked {
			t.Fatalf("used party released guard iteration%d state%s", iteration, state)
		}
		if !used && state != "CANCELLED" {
			t.Fatalf("unused cleanup did not win: %s", state)
		}
	}
}
func TestRosterRejects100GuestsBeforeAnyPartyWrite(t *testing.T) {
	h := newHarness(t)
	host := h.actor(t, true)
	emails := make([]string, 100)
	for i := range emails {
		emails[i] = fmt.Sprintf("full%03d@example.test", i)
	}
	status, data, _ := h.call(host, "POST", "/api/v1/parties", uuid.NewString(), object{"inviteeEmails": emails})
	requireStatus(t, status, 400, data)
	var count int
	if err := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM parties WHERE creator_id=$1`, host.id).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial writes count%d %v", count, err)
	}
}
