package worker

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

type Event struct {
	Generation  string          `json:"scenarioGeneration,omitempty"`
	ID          string          `json:"eventId"`
	RequestID   string          `json:"requestId,omitempty"`
	TraceID     string          `json:"traceId,omitempty"`
	Kind        string          `json:"kind"`
	Version     int             `json:"schemaVersion"`
	AggregateID string          `json:"aggregateId"`
	OccurredAt  time.Time       `json:"occurredAt"`
	ExpiresAt   time.Time       `json:"expiresAt"`
	Payload     json.RawMessage `json:"payload"`
}

func (e Event) Validate(now time.Time) error {
	if e.ID == "" || e.Kind == "" || e.Version != 1 {
		return errors.New("unsupported event envelope")
	}
	if !e.ExpiresAt.After(now) {
		return errors.New("expired event")
	}
	if e.OccurredAt.After(now.Add(time.Minute)) || e.ExpiresAt.After(e.OccurredAt.Add(30*24*time.Hour+time.Second)) {
		return errors.New("invalid event time bounds")
	}
	if len(e.Payload) > 65536 {
		return errors.New("oversize event")
	}
	var payload any
	if err := json.Unmarshal(e.Payload, &payload); err != nil {
		return errors.New("invalid event JSON")
	}
	var scan func(any) bool
	scan = func(v any) bool {
		switch x := v.(type) {
		case map[string]any:
			for k, v := range x {
				k = strings.ToLower(k)
				if strings.Contains(k, "email") || strings.Contains(k, "token") || strings.Contains(k, "secret") || k == "body" || k == "message" || k == "code" || k == "ip" {
					return true
				}
				if scan(v) {
					return true
				}
			}
		case []any:
			for _, v := range x {
				if scan(v) {
					return true
				}
			}
		}
		return false
	}
	if scan(payload) {
		return errors.New("private field in domain event")
	}
	return nil
}

func RetryDelay(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	if attempt > 6 {
		return time.Minute
	}
	d := time.Second * time.Duration(1<<attempt)
	if d > time.Minute {
		return time.Minute
	}
	return d
}

func NotificationMessage(id, recipient, subject, body string) ([]byte, error) {
	if strings.ContainsAny(id+recipient+subject, "\r\n") {
		return nil, errors.New("invalid mail header")
	}
	address, err := mail.ParseAddress(recipient)
	if err != nil || address.Address != recipient {
		return nil, errors.New("invalid recipient")
	}
	if len(body) > 32768 || len(subject) > 200 {
		return nil, errors.New("mail too large")
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: Watch Party <watch-party@example.test>\r\nTo: %s\r\nSubject: %s\r\nMessage-ID: <%s@watch-party.example.test>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", recipient, subject, id, body)
	return b.Bytes(), nil
}
