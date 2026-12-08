package worker

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"strings"
)

// Only server-defined bounded properties reach analytics. Replays use the original expiry.
func SanitizeAnalytics(e Event, secret string) (string, string, []byte, error) {
	var source map[string]any
	if err := json.Unmarshal(e.Payload, &source); err != nil {
		return "", "", nil, err
	}
	hash := func(scope string, value any) string {
		str, ok := value.(string)
		if !ok || str == "" {
			return ""
		}
		mac := hmac.New(sha256.New, []byte(secret+":analytics"))
		mac.Write([]byte(scope + ":" + str))
		return hex.EncodeToString(mac.Sum(nil))
	}
	account, party := hash("account", source["accountId"]), hash("party", source["partyId"])
	fields := map[string]string{
		"party.created":               "rosterSize createdAt expiresAt",
		"party.used":                  "firstGuest latencyFromCreationMs",
		"party.ended":                 "reason used roomAgeMs status cooldownReleased",
		"party.expired":               "reason used roomAgeMs",
		"guest.admitted":              "returning deviceType",
		"auth.started":                "signup",
		"auth.verified":               "signup latencyMs",
		"playback.started":            "kind startupMs billingClass contentId contentRevision playbackSessionId",
		"playback.interval":           "intervalId playbackSessionId ordinal durationMs billingClass contentId contentRevision certainty correctionVersion chargedMs startAt endAt",
		"playback.interval.corrected": "intervalId playbackSessionId ordinal durationMs billingClass contentId contentRevision certainty correctionVersion chargedMs startAt endAt",
		"playback.changed":            "contentId contentRevision hostEpoch sequence action",
		"playback.buffered":           "durationMs startup",
		"playback.drift":              "driftMs ready action",
		"host.unavailable":            "reason epoch pausedMs",
		"host.transferred":            "reason epoch pausedMs",
		"host.media.changed":          "readiness requestedState mediaSequence hostEpoch",
		"device.transferred":          "role oldEpoch newEpoch deviceEpoch",
		"quota.reserved":              "reservationId playbackSessionId reservedMs awardedMs",
		"quota.settled":               "reservationId playbackSessionId settledMs releasedMs uncertainMs",
		"quota.exhausted":             "activeSessionCount",
		"chat.accepted":               "messageLength rateLimited",
		"reaction.batch":              "emoji count",
		"premium.banner.impression":   "visibleMs",
		"premium.banner.clicked":      "placement",
		"entitlement.changed":         "premium simulated entitlementVersion",
		"premium.purchase.succeeded":  "simulated entitlementVersion purchaseId",
		"purchase.completed":          "sandbox entitlementVersion purchaseId",
		"retention.completed":         "table count oldestEligibleAgeMs",
		"retention.failed":            "table count oldestEligibleAgeMs",
		"invite.queued":               "channel deliveryAttempt",
		"invite.delivered":            "channel deliveryAttempt",
	}[e.Kind]
	allowed := map[string]bool{}
	for _, key := range strings.Fields(fields) {
		allowed[key] = true
	}
	result := map[string]any{}
	for key, value := range source {
		if !allowed[key] {
			continue
		}
		switch v := value.(type) {
		case string:
			if len(v) > 512 {
				continue
			}
			if strings.HasSuffix(key, "Id") && key != "contentId" {
				result[key] = hash(key, v)
			} else {
				result[key] = v
			}
		case float64, bool:
			result[key] = v
		case nil:
			result[key] = nil
		}
	}
	body, err := json.Marshal(result)
	return account, party, body, err
}

func (w *Worker) ingest(ctx context.Context, tx pgx.Tx, e Event) error {
	account, party, body, err := SanitizeAnalytics(e, w.cfg.EncryptionSecret)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO analytics_events(event_id,pseudonymous_account,pseudonymous_party,kind,occurred_at,expires_at,properties,demo_generation) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING`, e.ID, account, party, e.Kind, e.OccurredAt, e.ExpiresAt, body, e.Generation)
	if err != nil {
		return err
	}
	return w.analytics.Exec(ctx, `INSERT INTO watchparty.events(event_id,kind,occurred_at,expires_at,account_key,party_key,payload,version,demo_generation) VALUES(?,?,?,?,?,?,?,?,?)`, e.ID, e.Kind, e.OccurredAt, e.ExpiresAt, account, party, string(body), uint64(1), e.Generation)
}
