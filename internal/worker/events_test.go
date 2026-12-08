package worker

import (
	"encoding/json"
	"testing"
	"time"
)

func TestEnvelopeRejectsExpiredAndPrivatePayload(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	good := Event{ID: "e", Kind: "playback.interval", Version: 1, OccurredAt: now, ExpiresAt: now.Add(time.Hour), Payload: json.RawMessage(`{"durationMs":2000,"contentId":"sample-vod-1"}`)}
	if err := good.Validate(now); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Event){"expired": func(e *Event) { e.ExpiresAt = now }, "private": func(e *Event) { e.Payload = json.RawMessage(`{"email":"person@example.test"}`) }, "future": func(e *Event) { e.OccurredAt = now.Add(time.Hour) }, "bad-version": func(e *Event) { e.Version = 2 }} {
		t.Run(name, func(t *testing.T) {
			e := good
			change(&e)
			if e.Validate(now) == nil {
				t.Fatal("unsafe event accepted")
			}
		})
	}
}

func TestRetryDelayBoundedAndStable(t *testing.T) {
	if RetryDelay(0) != time.Second {
		t.Fatal("first retry must wait one second")
	}
	if RetryDelay(50) != time.Minute {
		t.Fatal("retry must cap at one minute")
	}
	if RetryDelay(-2) != time.Second {
		t.Fatal("negative attempt must not overflow")
	}
}

func TestNotificationMessageHasStableIdentityAndRejectsHeaderInjection(t *testing.T) {
	a, err := NotificationMessage("delivery-1", "recipient@example.test", "Invite", "secret link")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NotificationMessage("delivery-1", "recipient@example.test", "Invite", "secret link")
	if string(a) != string(b) {
		t.Fatal("retry changed message identity")
	}
	if _, err := NotificationMessage("delivery-1", "recipient@example.test\r\nBcc: bad@example.test", "Invite", "x"); err == nil {
		t.Fatal("SMTP header injection accepted")
	}
	if _, err := NotificationMessage("delivery-1", "recipient@example.test", "Invite\r\nBcc: bad@example.test", "x"); err == nil {
		t.Fatal("subject injection accepted")
	}
}

func TestSanitizeAnalyticsPseudonymizesAndAllowlists(t *testing.T) {
	event := Event{Kind: "playback.interval", Payload: json.RawMessage(`{"accountId":"raw-account","partyId":"raw-party","durationMs":1500,"contentId":"sample-vod-1","arbitrary":"should disappear"}`)}
	account, party, payload, err := SanitizeAnalytics(event, "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	if account == "" || party == "" || account == "raw-account" || party == "raw-party" {
		t.Fatal("missing pseudonymization")
	}
	var values map[string]any
	if err = json.Unmarshal(payload, &values); err != nil {
		t.Fatal(err)
	}
	if _, ok := values["accountId"]; ok {
		t.Fatal("raw account retained")
	}
	if _, ok := values["arbitrary"]; ok {
		t.Fatal("unknown analytics field retained")
	}
	if values["durationMs"] != float64(1500) || values["contentId"] != "sample-vod-1" {
		t.Fatal("approved measurement lost")
	}
	a, b, _, _ := SanitizeAnalytics(event, "test-secret")
	if a != account || b != party {
		t.Fatal("retry changed keys")
	}
}
