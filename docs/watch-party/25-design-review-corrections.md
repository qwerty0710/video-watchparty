# Design review corrections and regression acceptance

This records the four issues found in the Superpowers-assisted design review and the approved fixes. It also answers the follow-up about host seeking. **Status: specification corrected; application and its regression tests are still to be implemented by the coding agent.** See [contracts](10-http-websocket-and-error-contracts.md), [data model](09-data-model-and-retention.md), [test catalog](17-test-catalog-and-traceability.md), and [updated HLD](24-high-level-design-and-justification.md).

## 1. Healthy guest authority must refresh without new commands

**Root cause:** a guest snapshot had a five-second authority deadline, while renewal acknowledgement was defined only for the host. Command sequence could remain unchanged for a long movie scene, so an implementer could drop freshness updates or falsely pause every five seconds.

**Decision D-39 / FR-HOST-005:** maintain independent monotone authorityVersion. Every accepted ~1.5s host renewal publishes full party.authority state/anchor/deadline to every current member, including Premium guests without quota permits. A higher version refreshes authority even if playback sequence is identical. Reject older versions, stale epochs and regressing canonical state. An open socket/clock pong/private host ack never extends guest authority.

The same complete snapshot repairs a missed PAUSE broadcast. Gateways may retain only the newest queued version but must not dedupe on playback sequence alone. Loss of all fresh authority causes safe pause by the last five-second deadline.

**Regression:** TC-HOST-005 runs 60s without controls with Premium and sponsored guests; both remain eligible while deadlines advance. Drop host renewals and both stop by the last valid cutoff. TC-PLAY-007 delivers reordered versions, including identical command sequence, and checks no deadline/state regression.

## 2. Buffered hosts cannot renew a PLAYING state indefinitely

**Root cause:** the old fallback assumed a buffering host's lease would expire if its PAUSE was lost. A healthy socket can keep renewing even though its media is stalled.

**Decision D-40 / FR-HOST-006:** every host renewal carries latest complete HostMediaReport with mediaSequence, observedSequence, content identity/revision, readiness, requestedState and position. mediaSequence changes on readiness/intent/canonical-reference change; repeated identical reports are idempotent. The server atomically applies non-ready/paused state before granting a renewed deadline and publishes the resulting snapshot. Missing/conflicting/stale reports cannot renew cached READY playing authority.

An immediate host.media/PAUSE improves latency, but the next renewal repeats the same stalled state if that frame is lost. If renewals are also lost, the last lease expires. Later READY reports do not auto-resume; explicit PLAY must reference the latest ready report. This prevents an old delayed READY/position report from overriding a newer pause/seek.

**Regression:** TC-HOST-006 drops PAUSE and immediate host.media while delivering BUFFERING renewals. All guests pause despite successful renewals. READY alone stays paused; correct explicit PLAY resumes. Older report payloads cannot restore playing authority.

## 3. Measure all viewers; debit only sponsored viewing

**Root cause:** playback.interval originated only from quota settlement. Premium hosts and guests have no sponsored permit, so their confirmed duration and actual two-person overlap were missing.

**Decision D-41 / FR-OBS-002:** create immutable playback_sessions for all viewers. Common interval ingestion validates server-authorized playing/time/device bounds and produces canonical viewing intervals/events. Premium rows charge zero. Sponsored rows additionally settle a matching account reservation in the same ingestion workflow.

The canonical session report route and compatibility permit route normalize to identical session/ordinal/range identity. An array's first ordinal is in the request; item i uses ordinal+i. Ordinals do not reset when a session receives a new permit. Duplicate transport/adapters cannot create another interval, debit or watch event. Corrections are server-authorized versioned replacements, not another viewing period or permission to mutate a previously confirmed request.

Independent follow-up review found that different request keys could otherwise create two measurement sessions for one player. Session-open now returns the sole current segment under party/member/device authority, with partial unique index on open `(partyId,accountId)`. Segment close/open is atomic and historical time bounds cannot overlap for that same party/account. TC-OBS-006 exercises100 concurrent distinct-key opens and duplicate interval reporting. Different rooms still create independent sessions and add usage.

**Examples:**

| Viewers / duration | Confirmed viewing | Two-person overlap | Sponsored debit |
|---|---|---|---|
| Premium host60s + sponsored guest60s | 120 viewer-seconds | 60s | 60s |
| Premium host60s + Premium guest60s | 120 viewer-seconds | 60s | 0 |
| One guest sponsored30s then Premium30s | 60 viewer-seconds | Depends on other viewers | 30s |

**Regressions:** TC-OBS-002/003 cover mixed/all-Premium metrics, TC-Q-010 covers cross-adapter duplicate reporting, TC-OBS-005 covers entitlement cutover. Analytics uses confirmed duration, not charged_ms, for watch time; uncertain estimates remain a separate signal.

## 4. Delayed reports keep original title and billing class

**Root cause:** reservation stored a revision but no immutable contentId/session mapping, while current party state overwrites its title on each switch. Late settlement for A could be lost or attributed to B.

**Decision D-42 / FR-OBS-003:** session and reservation permanently bind original contentId/revision/class. Client cannot choose or rewrite those fields. A title, entitlement-class or device-generation change closes old session at server cutover and creates a new immutable segment. Same-title seeking keeps its segment.

Late authenticated reports may settle original authorized pre-cutover intervals, but cannot resume an old device or bill beyond cutoff. Resolve title/class from original session, never current playback_states. Retain mapping only within the approved identifiable retention period; do not accept reports that require resurrecting erased identities.

**Regression:** TC-OBS-004 plays guest A10s then B5s, delivers A last and asserts per-account A10s/B5s. TC-OBS-005 upgrades midway and retains the sponsored30s/Premium30s split without overlap. Database constraints reject a reservation bound to the wrong session/title/revision/class.

## 5. Host seek behavior

VOD supports host forward/backward seeking while paused or playing; live seek must remain inside the valid DVR range. Seek increments canonical playback sequence and moves all guests to the accepted target. It does not change title/revision/session or charge skipped media distance. Rewatching charges new actual playback seconds. A readiness stall invokes shared pause; explicit host PLAY resumes after readiness.

HostMediaReport.observedSequence prevents delayed pre-seek position from restoring an old anchor. A stale safety-pause report may pause the current canonical target but cannot apply its old position. TC-PLAY-008 verifies seek, stale report rejection, paused/live behavior and a play2s → skip60s → play2s example consuming4s.

## 6. Implementation and evidence boundary

No app code was present to patch. The corrections were made consistently in decisions, requirements, invariants, schema, public contracts, synchronization, quota, analytics, implementation tasks, fixtures, fault controls, demo instructions and the editable diagram. The historical conversation record remains unchanged.

Before edits, four read-only specification guards were false: party.authority absent, HostMediaReport absent, playback_sessions absent, reservation content_id absent. After edits these contracts are explicit. Link/ID/fence checks and independent review validate the handoff text; they are not application regression results.

The coding agent must still run real PostgreSQL races and browser playback tests. Production feasibility remains unproven: nominal five-second sponsored renewals approach198M/s at the full target, and ~1.5s guest authority delivery approaches660M/s. Added correctness contracts require measured coalescing/distribution; never solve traffic by dropping deadlines, losing pause state, skipping Premium duration or using eventual quota counters.

## 7. Traceability

| Finding | Decisions / requirements | Owning tasks | Regression cases |
|---|---|---|---|
| Guest lease freshness | D-39 / FR-HOST-005 | 5, 6, 11 | TC-HOST-005, TC-PLAY-007 |
| Lost buffered-host pause | D-40 / FR-HOST-006 | 5, 6, 11 | TC-HOST-006 |
| Premium measurement gap / duplicate segment | D-41 / FR-OBS-002 | 2, 6, 8, 10 | TC-OBS-002/003/006, TC-Q-010 |
| Original title/class attribution | D-42 / FR-OBS-003 | 2, 6, 8, 9, 10 | TC-OBS-004/005 |
| Host seeking clarification | Existing FR-PLAY-001/004, FR-Q-002 | 5, 6, 7, 8 | TC-PLAY-008, TC-LIVE-001 |
