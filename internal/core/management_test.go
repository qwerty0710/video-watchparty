package core

import (
	"context"
	"testing"
)

func TestPostgresCreatorManagementIsPrivateAndReissuesFixedRoster(t *testing.T) {
	f := newCoreFixture(t)
	own := f.call("hostA", "GET", "/api/v1/me/parties", nil, "", 200)
	if len(own["items"].([]any)) != 1 {
		t.Fatal("creator cannot recover own room")
	}
	roster := f.call("hostA", "GET", "/api/v1/parties/"+f.party+"/invitations", nil, "", 200)
	items := roster["items"].([]any)
	if len(items) != 1 {
		t.Fatal("fixed roster lost")
	}
	invite := items[0].(map[string]any)
	if invite["email"] != "guest.a@example.test" {
		t.Fatal("creator roster missing address")
	}
	if _, exists := invite["token"]; exists {
		t.Fatal("stored token exposed")
	}
	f.call("guestA", "GET", "/api/v1/parties/"+f.party+"/invitations", nil, "", 404)
	reissued := f.call("hostA", "POST", "/api/v1/parties/"+f.party+"/invitations/"+invite["invitationId"].(string)+"/reissue", object{}, "reissue-ui", 202)
	if reissued["url"] == "" {
		t.Fatal("replacement share link missing")
	}
	var count int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM invitations WHERE party_id=$1`, f.party).Scan(&count); err != nil || count != 1 {
		t.Fatal("reissue changed roster", err)
	}
}
func TestPostgresCreatorListAndCancelPreserveUsedCooldown(t *testing.T) {
	f := newCoreFixture(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `INSERT INTO auth_sessions(account_id,token_hash,expires_at) VALUES($1,$2,app_now()+interval '24 hours')`, fixtureID("hostB"), f.server.hash("session", "hostB")); err != nil {
		t.Fatal(err)
	}
	room := f.call("hostB", "POST", "/api/v1/parties", object{"inviteeEmails": []string{"outsider@example.test"}}, "unused", 201)
	id := room["partyId"].(string)
	mine := f.call("hostA", "GET", "/api/v1/me/parties", nil, "", 200)
	for _, item := range mine["items"].([]any) {
		if item.(map[string]any)["partyId"] == id {
			t.Fatal("another creator's room exposed")
		}
	}
	cancelled := f.call("hostB", "POST", "/api/v1/parties/"+id+"/cancel", object{"expectedStatus": "ACTIVE_UNUSED"}, "cancel", 200)
	if cancelled["cooldownReleased"] != true {
		t.Fatal("unused creation credit not released")
	}
	f.call("hostB", "POST", "/api/v1/parties", object{"inviteeEmails": []string{"outsider@example.test"}}, "replacement", 201)
	f.call("hostA", "POST", "/api/v1/parties/"+f.party+"/cancel", object{"expectedStatus": "ACTIVE_UNUSED"}, "stale-cancel", 409)
}
