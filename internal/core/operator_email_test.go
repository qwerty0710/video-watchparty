package core

import (
	"context"
	"testing"

	"github.com/adithya/watchparty/internal/db"
	"github.com/google/uuid"
)

func TestOperatorPremiumTargetsExactVerifiedEmail(t *testing.T) {
	f := newCoreFixture(t)
	ctx := context.Background()
	id := uuid.NewString()
	email := "hosta@example.test"
	cipher, err := db.EncryptNotification([]byte(email), "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.pool.Exec(ctx, `INSERT INTO accounts(id,display_name) VALUES($1,'hosta')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err = f.pool.Exec(ctx, `INSERT INTO email_identities(account_id,email_key,email_ciphertext,verified_at) VALUES($1,$2,$3,app_now())`, id, f.server.hash("email", email), cipher); err != nil {
		t.Fatal(err)
	}
	if _, err = f.pool.Exec(ctx, `INSERT INTO auth_sessions(account_id,token_hash,expires_at) VALUES($1,$2,app_now()+interval '1 hour')`, id, f.server.hash("session", "custom")); err != nil {
		t.Fatal(err)
	}
	f.call("", "POST", "/api/v1/demo/operator/entitlement", object{"email": "HostA@example.test", "premium": true}, "", 200)
	me := f.call("custom", "GET", "/api/v1/me", nil, "", 200)
	if me["account"].(map[string]any)["premium"] != true {
		t.Fatal("upgraded seeded alias instead of requested email")
	}
	f.call("custom", "POST", "/api/v1/parties", object{"inviteeEmails": []string{"guest.b@example.test"}}, "email-upgrade-create", 201)
	f.call("", "POST", "/api/v1/demo/operator/entitlement", object{"email": "absent@example.test", "premium": true}, "", 404)
	f.call("", "POST", "/api/v1/demo/operator/entitlement", object{"email": "pending@example.test", "premium": true}, "", 404)
	f.call("", "POST", "/api/v1/demo/operator/entitlement", object{"email": email, "accountAlias": "hostA", "premium": true}, "", 400)
	f.call("", "POST", "/api/v1/demo/operator/entitlement", object{"email": email, "premium": false}, "", 200)
	me = f.call("custom", "GET", "/api/v1/me", nil, "", 200)
	if me["account"].(map[string]any)["premium"] != false {
		t.Fatal("email downgrade did not apply")
	}
}
