package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type fault struct {
	Name      string  `json:"name"`
	Enabled   bool    `json:"enabled"`
	PartyID   *string `json:"partyId"`
	LatencyMs int64   `json:"latencyMs"`
}
type faultEntry struct {
	until time.Time
	items []fault
}
type faultCache struct {
	mu       sync.Mutex
	entries  map[string]faultEntry
	ackDrops map[string]time.Time
}

func newFaultCache() *faultCache {
	return &faultCache{entries: map[string]faultEntry{}, ackDrops: map[string]time.Time{}}
}
func (s *Server) fault(ctx context.Context, r *http.Request, party, name string) (fault, bool) {
	if !s.cfg.Demo {
		return fault{}, false
	}
	s.faults.mu.Lock()
	cached := s.faults.entries[party]
	s.faults.mu.Unlock()
	if time.Now().After(cached.until) {
		reply, err := s.execute(ctx, r, "GET", "/internal/faults?partyId="+url.QueryEscape(party), nil)
		if err != nil || reply.Status != 200 {
			return fault{}, false
		}
		var data struct {
			Faults []fault `json:"faults"`
		}
		if json.Unmarshal(reply.Body, &data) != nil {
			return fault{}, false
		}
		cached = faultEntry{time.Now().Add(500 * time.Millisecond), data.Faults}
		s.faults.mu.Lock()
		s.faults.entries[party] = cached
		s.faults.mu.Unlock()
	}
	for _, item := range cached.items {
		if item.Enabled && item.Name == name && (item.PartyID == nil || *item.PartyID == "" || *item.PartyID == party) {
			return item, true
		}
	}
	return fault{}, false
}
func (s *Server) dropHostFrame(ctx context.Context, r *http.Request, command clientEnvelope) bool {
	var payload map[string]json.RawMessage
	_ = json.Unmarshal(command.Payload, &payload)
	hostFrame := command.Type == "host.media" || command.Type == "playback.command" || (command.Type == "lease.renew" && len(payload["hostReport"]) > 0 && string(payload["hostReport"]) != "null")
	if !hostFrame {
		return false
	}
	if _, enabled := s.fault(ctx, r, command.PartyID, "host.transport.drop"); enabled {
		return true
	}
	_, pauseDrop := s.fault(ctx, r, command.PartyID, "host.pause.drop")
	return pauseDrop && (command.Type == "host.media" || (command.Type == "playback.command" && string(payload["action"]) == `"PAUSE"`))
}
func (s *Server) dropQuotaAck(ctx context.Context, r *http.Request, path string, request, reply []byte) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) != 5 || parts[0] != "api" || parts[1] != "v1" || parts[2] != "parties" || parts[4] != "permits" {
		return false
	}
	if _, enabled := s.fault(ctx, r, parts[3], "quota.ack.drop"); !enabled {
		return false
	}
	var in struct {
		RequestID string `json:"requestId"`
	}
	var out struct {
		AccountID string `json:"accountId"`
	}
	_ = json.Unmarshal(request, &in)
	_ = json.Unmarshal(reply, &out)
	if in.RequestID == "" || out.AccountID == "" {
		return false
	}
	key := parts[3] + ":" + out.AccountID + ":" + in.RequestID
	s.faults.mu.Lock()
	defer s.faults.mu.Unlock()
	now := time.Now()
	for id, at := range s.faults.ackDrops {
		if now.Sub(at) > 10*time.Minute {
			delete(s.faults.ackDrops, id)
		}
	}
	if _, exists := s.faults.ackDrops[key]; exists {
		return false
	}
	s.faults.ackDrops[key] = now
	return true
}
