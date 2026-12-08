# Observability, metrics, and experiments

## Principles

Correctness evidence and business analytics are separate. A growing watch-hours graph does not prove synchronization or quota correctness. Do not let analytics processing become a synchronous dependency of playback. Use durable outbox writes in the same transaction for critical domain events; publish asynchronously and consume idempotently by eventId.

## Event envelope

```ts
type AnalyticsEnvelope = {
  eventId: string; schemaVersion: 1; name: string;
  occurredAt: string; collectedAt: string; expiresAt: string;
  accountKey: string | null; partyKey: string | null;
  contentId: string | null; clientVersion: string;
  region: string; cell: string; demo: boolean; demoRunId: string | null;
  properties: Record<string, string | number | boolean | null>;
};
```

Pseudonymous account/party keys have a controlled retention-bound mapping. Properties are allowlisted per event, not arbitrary browser data. No email, tokens, chat text, full invite URLs, raw IP, or media signatures. Bound occurrence/collection delay and expire identifiable linkage no later than policy; do not extend retention forever on replay.

## Event dictionary

| Event | Producer / durability | Properties / counting rule |
|---|---|---|
| `party.created` | Party transaction / durable | createdAt, expiresAt, rosterSize; one per party |
| `party.used` | Admission transaction / durable | firstGuest=true, latencyFromCreationMs; once |
| `party.ended` / `party.expired` | Party/expiry worker / durable | reason, used, roomAgeMs; terminal dedupe |
| `invite.queued` / `invite.delivered` | Outbox/email adapter / durable | channel=mailpit, deliveryAttempt; dedupe provider message |
| `invite.opened` | Browser / best effort | source=link, anonymousVisitKey; not proof of verified identity |
| `auth.started` / `auth.verified` | Identity / durable verified | signup flag, latencyMs; no email |
| `guest.admitted` | Party transaction / durable | returning, deviceType; one logical admission versus rejoin distinguished |
| `playback.started` | Server-bound measurement session / durable | kind, startupMs, billingClass, immutable contentId/revision; every viewer, including Premium host; dedupe session start |
| `playback.interval` | Common validated playback measurement / durable | intervalId, playbackSessionId, ordinal, durationMs, billingClass, immutable contentId/revision, certainty, correctionVersion; all viewers; sponsored quota debit is a separate effect, not the event producer |
| `playback.interval.corrected` | Common measurement correction / durable | original intervalId + higher correctionVersion; consumers replace/delta prior contribution, never count a second viewing period |
| `playback.buffered` | Player / sampled | durationMs, startup versus rebuffer |
| `playback.drift` | Player / sampled | driftMs, ready flag, action; aggregate histograms |
| `host.unavailable` / `host.transferred` | Authority / durable | reason, epoch, pausedMs; count actual transition |
| `host.media.changed` | Authority / durable state transitions only | readiness, requestedState, mediaSequence, hostEpoch; no event per unchanged renewal required |
| `device.transferred` | Device transaction / durable | role, old/new epoch; no hardware fingerprint |
| `quota.reserved` / `quota.settled` | Account transaction / durable | awardedMs, settledMs, releasedMs, uncertainMs |
| `quota.exhausted` | Account transition / durable | activeSessionCount; avoid repeat every renewal |
| `chat.accepted` | Chat transaction / durable count | messageLength, rateLimited=false; no content |
| `reaction.batch` | Social / sampled | emoji category, count; not unique-user exactness claim |
| `premium.banner.impression` | Browser / best effort | visibleMs>=1000, session impression dedupe |
| `premium.banner.clicked` | Browser / best effort | placement=top, dedupe click ID |
| `premium.purchase.succeeded` | Purchase adapter / durable | simulated, entitlementVersion; unique purchase ID |
| `retention.completed` / `retention.failed` | Worker / durable operational | table, count, oldestEligibleAgeMs; no identities |

## Universal measurement and content attribution

Premium hosts, Premium guests and sponsored guests all emit server-validated intervals through one measurement service. It validates recorded membership/device/playing-authority/time bounds and writes one interval/outbox effect per `(playbackSessionId, ordinal)` interval (array items use consecutive ordinals). Only sponsored intervals additionally settle quota; Premium intervals have chargedMs=0 while retaining full confirmed viewing duration. Do not sample away these canonical durations or derive Premium watch time from sponsored settlements.

Each measurement session and sponsored reservation records immutable contentId/revision and billing class. On content change or Premium upgrade, close the previous segment at server cutover and open a new one. Delayed/corrected reports retain the original segment title/class and valid pre-cutover duration. No consumer looks up the party's current title for historical attribution. Duplicate permit-adapter/common-route reports produce one event; higher correctionVersion replaces an interval's previous aggregate contribution.

Group-viewing metrics compute overlap of distinct playing **accounts** within each party/title from all confirmed intervals, not merely from quota rows or admissions. Watch-hours sums add separate room sessions; unique viewers dedupe account/title. A 60s Premium host + 60s sponsored guest produces 120 viewer-seconds and 60s two-person overlap. Two Premium viewers produce the same viewing metrics with zero sponsored debit.

## Metric definitions

- Invitation open rate: distinct instrumented token opens / delivered invitations. Mail/security prefetch can inflate it; report limitation.
- Verified admission rate: distinct admitted invited accounts / delivered invitation identities. Show signup and existing-account cohorts separately.
- Meaningful viewing: >=60 confirmed playback seconds/account/title; count sponsored and Premium separately. For <60s samples use deterministic operator seed rather than redefining production metric.
- Group viewing: >=2 simultaneous admitted, actually playing accounts for >=60s; do not count host-only rooms as social success.
- Content popularity: distinct hosts selecting title, distinct parties, distinct viewers, confirmed hours, completion bands for VOD, live duration, repeated sessions. Normalize by exposures and content availability.
- Social engagement: accepted messages/reactions per confirmed viewer-hour; sampled reaction count has uncertainty.
- Premium association: 1d/7d/30d after a qualifying party interaction, with unique purchaser denominator and clear existing-Premium exclusion.
- Quality-adjusted funnel: break out technical failures, host absence, allowance exhaustion, wrong-email denial, and voluntary abandonment.

Purchases can be associated with multiple titles. Primary reporting uses most recent qualifying title within window; also show an unallocated/multi-touch analysis separately. Do not sum per-title attributed purchases into a platform total without deduplication.

## Attribution versus experiment

Last-touch association is not causal. Future production experiment randomizes eligible accounts (or social clusters to reduce invitation spillover) into feature eligibility/control before exposure. Primary metric: incremental Premium conversion among eligible non-Premium accounts; secondary: activated accounts, confirmed hours, retention, cost. Guardrails: host churn, buffering, privacy/abuse events. Predeclare experiment duration/power with real baseline data, not fabricated conversion rates.

Local demo uses simulated purchases and seeded exposure, prominently labeled. It demonstrates pipeline and attribution mechanics only. Identifiable exposures expire at 30d; conversions arriving later cannot use erased identity linkage. Cohort aggregates may survive if irreversible and sufficiently broad; publish missing attribution rather than retaining identifiers secretly.

## Technical dashboards

| View | Charts / useful dimensions |
|---|---|
| Overview | Active rooms, accounts, sockets; create/admit success/latency; region/cell |
| Playback | Command latency, drift histogram, readiness exclusions, startup, buffering, host pause reasons |
| Authority | Lease renewals/failures, stale command rejection, transfer conflicts, takeover duration |
| Quota | Reserved/confirmed/uncertain/released totals; renewal latency; invariant violations; no per-user label |
| Social | Accepted/rate-limited messages, reaction drops, backlog; region/client version |
| Data pipeline | Outbox oldest age, retry/dead-letter counts, consumer lag, duplicates suppressed |
| Privacy | Chat deletion lag, analytics erasure age, restore quarantine status |
| Product | Invite funnel, title interest, repeat participation, sandbox conversions |

Metric labels: bounded route template, status class, error code, region, cell, content kind, approved client version bucket. A small local catalog may appear in operator data tables; do not create unbounded Prometheus labels for every title, party, or account. Correlations belong in controlled sampled traces/logs with retention.

## Alerts and runbook actions

- Any quota invariant breach or accepted stale host epoch: immediate high severity; freeze affected account/party authority and inspect transaction evidence.
- Core success SLI burn: multi-window 5m/1h burn alerts; diagnose dependency/cell, protect active rooms before scaling creation.
- p99 drift >2s for 5m with adequate sample count: check authority latency, media readiness, client version.
- Outbox oldest age >60s warn, >5m critical; protect disk and retain critical events.
- Chat deletion >60s warn locally; identifiable retention job failure >1h alert. Access filtering remains enforced.
- Reconnect spike >3x baseline: inspect gateway/AZ, enable full jitter, avoid synchronized replay.

## Verification

TC-OBS-001 proves outbox replay/dedupe. TC-OBS-002/003 prove mixed/all-Premium confirmed duration and actual group overlap with zero Premium quota. TC-OBS-004 proves delayed A settlement after switch to B remains A. TC-OBS-005 proves upgrade cutover keeps title/class history without duplicated duration. TC-Q-010 proves both reporting adapters share dedupe. TC-CONV-001 proves synthetic purchase attribution; TC-RET-001 proves erasure. Compare dashboard hours with the common validated ledger, not unvalidated browser analytics events.
