package core

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestPostgresGuestLiveSourceChangeCannotInterruptHost(t *testing.T) {
	f := newCoreFixture(t)
	change := f.hostCommand("playback.command", "live-guest-source-content", object{"hostEpoch": 1, "contentRevision": 1, "action": "CHANGE_CONTENT", "contentId": "sample-live-1"}, 200)
	f.snapshot = change["result"].(map[string]any)["snapshot"].(map[string]any)
	report := object{"mediaSequence": 1, "observedSequence": f.snapshot["sequence"], "contentId": "sample-live-1", "contentRevision": 2, "readiness": "READY", "requestedState": "PLAYING", "positionMs": 0, "programTime": time.Now().UTC().Add(-10 * time.Second)}
	ready := f.hostCommand("lease.renew", "live-guest-source-ready", object{"expectedEpoch": f.host.Epoch, "hostReport": report}, 200)
	f.snapshot = ready["result"].(map[string]any)["snapshot"].(map[string]any)
	play := f.hostCommand("playback.command", "live-guest-source-play", object{"hostEpoch": 1, "contentRevision": 2, "action": "PLAY", "mediaSequence": 1}, 200)
	f.snapshot = play["result"].(map[string]any)["snapshot"].(map[string]any)
	f.call("", "POST", "/api/v1/demo/operator/entitlement", object{"accountAlias": "guestA", "premium": true}, "", 200)
	open := func(alias string, l lease, key string) object {
		return f.call(alias, "POST", "/api/v1/playback-sessions", object{"partyId": f.party, "deviceSessionId": l.Device, "deviceEpoch": l.Epoch, "connectionGeneration": l.Generation, "contentRevision": 2}, key, 200)
	}
	host := open("hostA", f.host, "live-source-host")
	guest := open("guestA", f.guest, "live-source-guest")
	path := func(seg object, l lease) string {
		return fmt.Sprintf("/internal/media-authorize?partyId=%s&playbackSessionId=%s&deviceSessionId=%s&deviceEpoch=%d&connectionGeneration=%d&file=index.m3u8&contentId=sample-live-1&bootstrap=true", f.party, seg["id"], l.Device, l.Epoch, l.Generation)
	}
	f.call("guestA", "GET", path(guest, f.guest)+"&liveGeneration=source-one", nil, "", 200)
	var generation string
	if err := f.pool.QueryRow(context.Background(), `SELECT live_generation FROM playback_states WHERE party_id=$1`, f.party).Scan(&generation); err != nil || generation != "" {
		t.Fatalf("guest initialized shared source generation: %q %v", generation, err)
	}
	f.call("hostA", "GET", path(host, f.host)+"&liveGeneration=source-one", nil, "", 200)
	f.call("guestA", "GET", path(guest, f.guest)+"&liveGeneration=source-two", nil, "", 409)
	var state string
	var revision, sequence int64
	if err := f.pool.QueryRow(context.Background(), `SELECT state,content_revision,sequence,live_generation FROM playback_states WHERE party_id=$1`, f.party).Scan(&state, &revision, &sequence, &generation); err != nil || state != "PLAYING" || revision != 2 || sequence != int64(f.snapshot["sequence"].(float64)) || generation != "source-one" {
		t.Fatalf("guest changed host timeline: state=%s revision=%d generation=%s err=%v", state, revision, generation, err)
	}
	var closed bool
	if err := f.pool.QueryRow(context.Background(), `SELECT bool_or(ended_at IS NOT NULL) FROM playback_sessions WHERE party_id=$1`, f.party).Scan(&closed); err != nil || closed {
		t.Fatalf("guest closed viewer sessions: %v %v", closed, err)
	}
}
