package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type clientEnvelope struct {
	V                    int             `json:"v"`
	Type                 string          `json:"type"`
	RequestID            string          `json:"requestId"`
	PartyID              string          `json:"partyId"`
	DeviceSessionID      string          `json:"deviceSessionId"`
	DeviceEpoch          int64           `json:"deviceEpoch"`
	ConnectionGeneration int64           `json:"connectionGeneration"`
	Payload              json.RawMessage `json:"payload"`
}

var socketCount atomic.Int64

func (s *Server) socket(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != s.cfg.Origin {
		problem(w, 403, "INVALID_ORIGIN")
		return
	}
	party := r.URL.Query().Get("partyId")
	if _, err := uuid.Parse(party); err != nil {
		problem(w, 400, "INVALID_INPUT")
		return
	}
	if socketCount.Add(1) > 10000 {
		socketCount.Add(-1)
		problem(w, 429, "CAPACITY_LIMITED")
		return
	}
	defer socketCount.Add(-1)
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(16 << 10)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	initial, stop := context.WithTimeout(ctx, 5*time.Second)
	_, raw, err := conn.Read(initial)
	stop()
	if err != nil {
		return
	}
	proof, err := decodeEnvelope(raw, party)
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "invalid device proof")
		return
	}
	reply, err := s.execute(ctx, r, "POST", "/internal/command", raw)
	if err != nil || reply.Status != 200 {
		_ = conn.Close(websocket.StatusPolicyViolation, "admission required")
		return
	}
	outgoing, unsubscribe := s.hub.subscribe(party)
	defer unsubscribe()
	private := make(chan []byte, 16)
	var pubsub *redis.PubSub
	var remote <-chan *redis.Message
	if s.redis != nil {
		pubsub = s.redis.Subscribe(ctx, "wp:party:"+party)
		remote = pubsub.Channel(redis.WithChannelSize(32))
		defer pubsub.Close()
	}
	s.commandResult(ctx, party, proof, reply.Body, private)
	proofQuery := url.Values{"deviceSessionId": {proof.DeviceSessionID}, "deviceEpoch": {strconv.FormatInt(proof.DeviceEpoch, 10)}, "connectionGeneration": {strconv.FormatInt(proof.ConnectionGeneration, 10)}}
	snapshotPath := "/api/v1/parties/" + party + "/snapshot?" + proofQuery.Encode()
	metadata, _ := s.execute(ctx, r, "GET", "/api/v1/parties/"+party, nil)
	var role struct {
		Creator bool `json:"creator"`
	}
	if metadata != nil {
		_ = json.Unmarshal(metadata.Body, &role)
	}
	go func() {
		defer cancel()
		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()
		sendOne := func(data []byte) bool {
			bounded, done := context.WithTimeout(ctx, 3*time.Second)
			defer done()
			return conn.Write(bounded, websocket.MessageText, data) == nil
		}
		var previousSnapshot []byte
		send := func(data []byte) bool {
			var event struct {
				Type string `json:"type"`
			}
			_ = json.Unmarshal(data, &event)
			snapshot := event.Type == "party.authority" || event.Type == "playback.snapshot"
			if snapshot && !role.Creator {
				if delay, on := s.fault(ctx, r, party, "playback.delivery.delay"); on {
					ms := delay.LatencyMs
					if ms <= 0 {
						ms = 500
					}
					if ms > 5000 {
						ms = 5000
					}
					timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
					select {
					case <-timer.C:
					case <-ctx.Done():
						timer.Stop()
						return false
					}
				}
			}
			if !sendOne(data) {
				return false
			}
			if snapshot && !role.Creator {
				_, reorderAuthority := s.fault(ctx, r, party, "authority.delivery.reorder")
				_, reorderPlayback := s.fault(ctx, r, party, "playback.delivery.reorder")
				if (reorderAuthority || reorderPlayback) && len(previousSnapshot) > 0 {
					if !sendOne(previousSnapshot) {
						return false
					}
				}
				previousSnapshot = append(previousSnapshot[:0], data...)
			}
			return true
		}
		authorize := func() bool {
			state, e := s.execute(ctx, r, "GET", snapshotPath, nil)
			return e == nil && state.Status == 200
		}
		for {
			select {
			case <-ctx.Done():
				return
			case data := <-private:
				if !send(data) {
					return
				}
			case data := <-outgoing:
				if !authorize() {
					return
				}
				if !send(data) {
					return
				}
			case message, ok := <-remote:
				if !ok {
					remote = nil
					continue
				}
				if !authorize() {
					return
				}
				if !send([]byte(message.Payload)) {
					return
				}
			case <-ticker.C:
				state, e := s.execute(ctx, r, "GET", snapshotPath, nil)
				if e != nil || state.Status == 503 {
					if !send(envelope("service.degraded", party, map[string]string{"code": "AUTHORITY_UNAVAILABLE"})) {
						return
					}
					continue
				}
				if state.Status != 200 {
					return
				}
				var data map[string]json.RawMessage
				if json.Unmarshal(state.Body, &data) != nil {
					return
				}
				snapshot := data["snapshot"]
				if len(snapshot) == 0 {
					snapshot = state.Body
				}
				if !send(envelope("party.authority", party, snapshot)) {
					return
				}
				if s.redis != nil {
					_ = s.redis.Set(ctx, "wp:presence:"+party+":"+proof.DeviceSessionID, "gateway", 10*time.Second).Err()
				}
			}
		}
	}()
	for {
		_, raw, err = conn.Read(ctx)
		if err != nil {
			return
		}
		command, err := decodeEnvelope(raw, party)
		if err != nil || command.DeviceSessionID != proof.DeviceSessionID || command.DeviceEpoch != proof.DeviceEpoch || command.ConnectionGeneration != proof.ConnectionGeneration {
			_ = conn.Close(websocket.StatusPolicyViolation, "device proof changed")
			return
		}
		if s.dropHostFrame(ctx, r, command) {
			continue
		}
		reply, err = s.execute(ctx, r, "POST", "/internal/command", raw)
		if err != nil {
			select {
			case private <- envelope("command.error", party, map[string]any{"code": "AUTHORITY_UNAVAILABLE", "requestId": command.RequestID}):
			default:
			}
			continue
		}
		if reply.Status != 200 {
			select {
			case private <- envelope("command.error", party, json.RawMessage(reply.Body)):
			default:
			}
			continue
		}
		s.commandResult(ctx, party, command, reply.Body, private)
	}
}
func decodeEnvelope(raw []byte, party string) (clientEnvelope, error) {
	var command clientEnvelope
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&command)
	if err != nil {
		return command, err
	}
	if command.V != 1 || command.PartyID != party || command.DeviceSessionID == "" || command.DeviceEpoch < 1 || command.ConnectionGeneration < 1 || command.RequestID == "" {
		return command, &json.UnmarshalTypeError{Value: "invalid envelope"}
	}
	return command, nil
}
func envelope(kind, party string, payload any) []byte {
	raw, _ := json.Marshal(map[string]any{"v": 1, "type": kind, "eventId": uuid.NewString(), "partyId": party, "serverTime": time.Now().UTC().Format(time.RFC3339Nano), "payload": payload})
	return raw
}
func (s *Server) commandResult(ctx context.Context, party string, command clientEnvelope, raw []byte, private chan []byte) {
	var result struct {
		Result json.RawMessage   `json:"result"`
		Events []json.RawMessage `json:"events"`
	}
	if json.Unmarshal(raw, &result) != nil {
		return
	}
	body := result.Result
	if len(body) == 0 {
		body = raw
	}
	kind := "command.ack"
	switch command.Type {
	case "lease.renew":
		kind = "lease.renewed"
	case "snapshot.request":
		kind = "playback.snapshot"
	case "chat.send":
		kind = "chat.accepted"
	case "clock.ping":
		kind = "clock.pong"
	}
	select {
	case private <- envelope(kind, party, body):
	default:
	}
	for _, event := range result.Events {
		var scoped struct {
			PartyID string `json:"partyId"`
		}
		if json.Unmarshal(event, &scoped) != nil || scoped.PartyID != party {
			continue
		}
		if s.redis != nil {
			if err := s.redis.Publish(ctx, "wp:party:"+party, event).Err(); err == nil {
				continue
			}
		}
		s.hub.publish(party, event)
	}
}
