package core

import (
	"context"
	"testing"
)

func TestPostgresHostRefreshPreservesGuestSessionAndProof(t *testing.T) {
	f := newCoreFixture(t)
	f.readyAndPlay()
	guest := f.openGuest("guest-before-host-refresh")
	oldHost := f.host
	admitted := f.call("hostA", "POST", "/api/v1/parties/"+f.party+"/admissions", object{"deviceSessionId": f.host.Device}, "host-refresh", 200)
	f.host = parseLease(admitted["deviceLease"])
	f.snapshot = admitted["snapshot"].(map[string]any)
	if f.snapshot["state"] != "PAUSED" || f.host.Generation <= oldHost.Generation {
		t.Fatal("host reconnect must pause and fence its old connection")
	}
	var ended bool
	if err := f.pool.QueryRow(context.Background(), `SELECT ended_at IS NOT NULL FROM playback_sessions WHERE id=$1`, guest["id"]).Scan(&ended); err != nil || ended {
		t.Fatalf("host refresh closed the unchanged guest session: ended=%t err=%v", ended, err)
	}
	f.host = oldHost
	f.hostCommand("playback.command", "old-host-after-refresh", object{"hostEpoch": f.snapshot["hostEpoch"], "contentRevision": 1, "action": "PLAY", "mediaSequence": 1}, 403)
	f.host = parseLease(admitted["deviceLease"])
	result := f.hostCommand("lease.renew", "ready-after-host-refresh", object{"expectedEpoch": f.host.Epoch, "hostReport": object{"mediaSequence": 1, "observedSequence": f.snapshot["sequence"], "contentId": "sample-vod-1", "contentRevision": 1, "readiness": "READY", "requestedState": "PLAYING", "positionMs": 0, "programTime": nil}}, 200)
	f.snapshot = result["result"].(map[string]any)["snapshot"].(map[string]any)
	result = f.hostCommand("playback.command", "play-after-host-refresh", object{"hostEpoch": f.snapshot["hostEpoch"], "contentRevision": 1, "action": "PLAY", "mediaSequence": 1}, 200)
	f.snapshot = result["result"].(map[string]any)["snapshot"].(map[string]any)
	f.guestPermit(guest, "guest-after-host-refresh", 1000)
	after := f.openGuest("guest-still-same")
	if after["id"] != guest["id"] {
		t.Fatal("guest identity changed on another account's reconnect")
	}
}
