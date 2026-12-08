# Flow clarifications: delivery, support, playback and time

This records the owner's follow-up questions about the end-to-end flow. It clarifies the existing invariants, recommends queued notification delivery, and preserves a future customer-care extension point. It does not implement support tooling or change current cooldown/allowance rules.

## 1. Outbox and queue solve different problems

Recommended flow:

```text
Create room + fixed authorized roster + outbox intent in one transaction
  → publisher / CDC
  → queue or durable stream
  → bounded per-recipient notification workers
  → email or platform in-app delivery

Creator can share an authorized invite link through personal chat independently.
```

Outbox prevents a committed party's notification intent disappearing if the process crashes before publication. Queue/stream buffers bursts and lets workers rate-limit/retry delivery. They are complementary. A direct database-write plus queue-publish pair has a dual-write failure window; personal sharing does not remove that technical distinction.

Persist the full private allowlist before returning usable share links. Notification workers deliver existing invitations; they must not become the authority that enrolls/invites people afterward. Otherwise a personal-chat recipient could arrive before the worker and be incorrectly denied, or membership could depend on delivery order. Delivery success never counts as admission or marks the party used.

At high volume, one party-level dispatch intent can fan out to up to99 logical recipient/channel jobs asynchronously. Stable delivery IDs and per-channel dedupe prevent retries from creating new invitations or repeated in-app entries. Retry failed recipients independently and keep a dead-letter/recovery path. Workers must check the original party/invitation validity before sending; no delayed job extends the24h expiry. A failed in-app/email channel does not block a valid personally shared link.

In-app delivery requires an existing platform account. A new invited identity can receive email/personal link first; login/signup verifies the email before access. No personal-chat provider integration or contact scraping is needed. Local demo remains Mailpit-based; production email/in-app adapters are integration boundaries.

Queues smooth load and isolate providers; they do not reduce the total number of selected identities or recipients. Personal sharing can reduce provider deliveries if the product suppresses optional notifications for those invites. That suppression is a channel policy, not permission to omit the authorization roster or durable notification intent for jobs actually requested.

## 2. Future customer-care restoration

Interpretation to confirm before implementation: Premium creators have a seven-day **party-creation** restriction, not the sponsored24h viewing quota. Restoring a Premium creator would normally mean an audited creation-credit/eligibility override. Correcting a non-Premium guest's wrongly charged viewing is a different action. Do not silently apply a guest quota credit to a creator cooldown.

Keep these extension points available now:

- Correlate playback failures using incident/request/party/session IDs, client error code, server time, content/revision, authority/device epoch, permit/reservation IDs and measurement/reconciliation status.
- Record authorizations, confirmed usage and uncertain/in-flight reservations durably. Premium hosts/guests are measured too, so evidence covers all party members.
- A future support action must be a separate append-only, role-authorized, idempotent adjustment with operator identity, reason, evidence references, policy version and target account/party. Apply through account authority; do not rewrite original usedAt/createdAt/history or let delayed old actions release a newer guard.
- Terminate/fence the qualifying attempt and reconcile all relevant sessions before an automatic no-watch credit. Missing logs, missing client reports, downloaded bytes or an empty lagging dashboard are not proof that nobody watched. Uncertain consumption requires investigation/policy, not unconditional refund.
- Retain only permitted evidence inside the30d identifiable-data policy; no chat bodies, raw tokens or emails in diagnostic logs. Production staff authorization is separate from the local demo operator shortcut.

The suggested one-hour threshold is a future policy choice: elapsed attempt time, aggregate viewer time, per-viewer time, claim age or credit amount produce different outcomes. Do not activate a rule until that meaning and treatment of uncertain usage are decided. No customer-care UI, automatic reset, new production endpoint or one-hour exception is part of the current implementation plan.

## 3. Playback state terminology

| Field/concept | Meaning |
|---|---|
| contentId | Logical movie, episode or live event selected for the party; not an individual HLS segment or bitrate variant |
| contentRevision | Generation of selected content/timeline; changes on title switch or incompatible live restart, not an ordinary seek |
| state | Canonical PLAYING or PAUSED |
| anchorPositionMs | Accepted position at the anchor timestamp; a seek replaces this anchor |
| anchoredAt / server timestamp | Authoritative time that lets guests calculate where a playing stream should be now |
| sequence | Order of accepted timeline changes; stale play/pause/seek events cannot overwrite newer ones |
| hostEpoch | Generation of host ownership; takeover fences all previous-host commands |
| authorityVersion | Freshness of host authority, independently advancing during renewal even with no new control command |
| device epoch / connection generation | Fence replaced participant devices and duplicate/reconnected player connections |
| HostMediaReport | Current host readiness/intent plus observed canonical sequence; prevents a buffering but connected host from keeping everyone PLAYING |

Example: anchor position10:00 at server12:00:00, statePLAYING/rate1 means target10:03 at estimated server12:00:03. Viewer aligns to that target. The host selects controls; the service validates and persists the canonical anchor.

## 4. Playback revocation and rolling-window restoration

Client gates stop the UI/player quickly, but client cooperation is not the only production enforcement. Account authority denies new reservations at exhaustion. Media authorization/DRM/signed segment access is bounded by session/device/host/room/allowance validity. Stop extending those authorizations when eligibility ends. Already buffered or decoded content and license behavior bound revocation precision; a browser timer cannot erase downloaded video or prove anti-tamper enforcement.

Recompute allowance from the account ledger at resume and each new reservation. A display/cache value such as remaining5min is not a fresh grant. Optimized cached aggregates need expiry/rolling-window watermarks; historical seconds age out continuously while new seconds enter. There is no fixed30d reset instant for the entire account.

### Owner's numerical example

Assume one sponsored session, no other viewing or adjustments, and ignore short-lived reservation encumbrance for the arithmetic. Start on2026-01-01 at00:00 UTC; watch23h55m until23:55. Then remain stopped for29d23h56m. Resume is2026-01-31 at23:51 UTC, so the lookback begins2026-01-01 at23:51. Only the final4m of old viewing remains in the window.

| Point | Old viewing still counted | New viewing after resume | Remaining allowance |
|---|---|---|---|
| Resume | 4m | 0 | 23h56m |
| After4m watching | 0 | 4m | 23h56m |
| After5m watching | 0 | 5m | 23h55m |

Thus a stale5m cache would be wrong at resume already. While old use disappears and new viewing enters at the same rate, the balance can remain steady. It reaches24h only when no viewing remains in the preceding30d; continued watching itself prevents a full24h balance. TC-Q-011 captures this exact case and a stale-cache check.

## 5. Clock estimation

Production servers synchronize UTC using managed time synchronization/NTP (commonly chrony) and monitor skew. Authoritative transaction/lease decisions use the owning service/database time with bounded-skew/fencing rules; a browser timestamp never grants allowance or ownership. Use monotonic clocks for elapsed timers so wall-clock corrections do not extend a lease.

Browsers do not change their operating-system clocks or copy the host's local clock. They estimate the offset to server time using ping/reply samples. With client-sendC1, server-receiveS2, server-sendS3 and client-receiveC4:

```text
network RTT = (C4 - C1) - (S3 - S2)
estimated server-minus-client offset = ((S2 - C1) + (S3 - C4)) / 2
estimated server now = current client monotonic reading + estimated offset
```

Use consistent millisecond units and the same local monotonic reference for C1/C4/current reading. Several low-RTT samples reduce processing/queueing error; resample periodically and after reconnect/suspension. This estimates, rather than perfectly eliminates, asymmetric latency. Track uncertainty and pause/revalidate when a deadline cannot be safely established. The same server timeline plus drift correction aligns all viewers; clients do not need pairwise clock synchronization.

## 6. DVR window

DVR means Digital Video Recorder. For a live stream, the DVR window is the retained, currently seekable portion behind the live edge. Example: at live time20:00 with a2-minute window, playback may seek roughly19:58–20:00. The interval moves forward; eventually old segments are unavailable. Host20s behind live is valid while that position remains in range.

If a host pauses beyond the retained window, pause/resynchronize the party to a valid common timestamp instead of letting guests independently jump. The media provider configures DVR retention; a24h party lifetime does not imply24h of rewind. VOD normally exposes the full asset duration rather than a moving live window.
