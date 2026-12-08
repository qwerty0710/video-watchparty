package core

import (
	"context"
	"testing"
)

func TestPostgresClaimedGuestCanLeaveAndRejoin(t *testing.T) {
	f := newCoreFixture(t)
	f.call("guestA", "POST", "/api/v1/parties/"+f.party+"/leave", object{"deviceSessionId": f.guest.Device, "deviceEpoch": f.guest.Epoch}, "leave-rejoin", 204)
	f.call("guestA", "GET", "/api/v1/parties/"+f.party, nil, "", 200)
	admission := f.call("guestA", "POST", "/api/v1/parties/"+f.party+"/admissions", object{"deviceSessionId": f.guest.Device}, "return-rejoin", 200)
	next := parseLease(admission["deviceLease"])
	if next.Generation <= f.guest.Generation {
		t.Fatal("rejoin did not fence old connection")
	}
	f.call("guestA", "POST", "/api/v1/parties/"+f.party+"/admissions", object{"deviceSessionId": f.guest.Device}, "refresh-rejoin", 200)
	var claimed bool
	if err := f.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM invitations WHERE party_id=$1 AND claimed_account_id=$2)`, f.party, fixtureID("guestA")).Scan(&claimed); err != nil || !claimed {
		t.Fatalf("claim lost on leave: %v", err)
	}
}
