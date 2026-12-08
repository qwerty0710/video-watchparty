# State machines, invariants, and race handling

All time comparisons use authoritative clock services. Database checks and unique constraints enforce rules even if two HTTP handlers run simultaneously.

## Party lifecycle

```text
ACTIVE_UNUSED --first guest admission--> ACTIVE_USED
ACTIVE_UNUSED --explicit cleanup-------> CANCELLED (eligibility released)
ACTIVE_UNUSED --expiresAt--------------> EXPIRED (cleanup can release unused eligibility)
ACTIVE_USED   --host ends--------------> ENDED (eligibility preserved)
ACTIVE_USED   --expiresAt--------------> EXPIRED (eligibility preserved)
```

`usedAt` is immutable once set; terminal `status` does not erase it. At `now >= expiresAt`, an otherwise active database row is effectively expired. No API permits transition from terminal to active. `usedAt` is admission time, not first video frame.

## Creator eligibility

`AVAILABLE → RESERVED(partyId, createdAt, blockedUntil)`. New creation after `blockedUntil` replaces expired reservation under creator lock. Unused logical cleanup may release only the reservation matching that party. Old cleanup must not remove a newer party's reservation. Used-party end does not release it. At exact boundary new create is permitted.

## Invitation and admission

`ISSUED → CLAIMED(accountId)` by matching verified email; expiry/revocation blocks future use. Reissuance rotates token hash, not identity or expiry. Existing bound account rejoins idempotently. Guest admission and usedAt happen together; host admission never sets usedAt.

Roster capacity is selected at creation, not a rolling concurrent headcount. Devices never consume extra identity slots.

## Devices and host

Guest lease key `(partyId, accountId)` has `deviceSessionId`, `epoch`, `connectionGeneration`, `validUntil`. `ABSENT → ACTIVE`, `ACTIVE → ACTIVE(new device, epoch+1)` only explicit transfer, then `ACTIVE → EXPIRED/LEFT`. Old sockets may remain connected but have no authority. A page reload on the same device session may resume if account and epoch still match after replacing its previous playback connection generation.

Two tabs cannot reuse one device ID to obtain two active players in one room. Bind the lease to one current connection generation; same-device reconnect increments it and fences the previous connection. Commands/permits carry epoch and generation. Do not return a previous connection's permit as a new grant; settle/expire that reservation safely. Different device IDs require explicit transfer. Normal guest lease lifetime is 30s, renewed every ~10s; host remains <=5s and is the tighter media authority gate.

Host additionally holds party host epoch. Transfer increments both relevant fencing values in the same transaction and anchors playback paused at the last authoritative position. Simultaneous transfer callers submit expected epoch; exactly one wins, loser reloads and requires another explicit action.

Authority renewal every ~1.5s, lease max 5s. Do not extend authority beyond party expiry or verified entitlement validity. A host lease that lapses causes server to materialize a paused snapshot at its cutoff. This prevents the timeline from advancing invisibly while no host exists.

Each successful host renewal increments durable `authorityVersion` and broadcasts `party.authority` with current state, anchor and renewed deadline to every current guest, including Premium accounts. Version is independent of playback command sequence. Guests accept same-sequence/higher-version updates and never renew authority from a transport ping or private host acknowledgement. Transfer/expiry/readiness transitions also increment authorityVersion; old-version delivery cannot restore old deadlines or PLAYING state.

Host renewals must carry the latest monotone HostMediaReport (readiness, requested playback intent, content revision and position). Under the same party transaction, non-READY or PAUSED-intent reports materialize canonical PAUSED before renewal is granted. Identical reports repeat safely; stale or conflicting reports cannot renew playing authority. Losing the separate PAUSE does not defeat this because the next renewal repeats the stalled state. READY recovery alone does not resume; explicit PLAY must reference the latest READY/PLAYING-intent mediaSequence. If no renewals arrive, pause at the previous deadline. Guests observe these transitions through full authority snapshots, not deadline-only keepalives.

## Playback

`NO_CONTENT → LOADING → PAUSED ↔ PLAYING`, with `WAITING_FOR_HOST`, `BUFFERING`, `QUOTA_EXHAUSTED`, `EXPIRED`, and `ERROR` as explicit client display states. Server snapshot remains paused/playing with reason; local buffering never grants independent timeline control. Content switch increments revision, resets timeline, and requires readiness. Old-revision commands/reports are rejected or settled only against their original permits.

## Universal measurement-session lifecycle

Every host and guest has an immutable content/billing segment in `playback_sessions`, whether Premium or sponsored. `OPEN → CLOSED` at content change, billing-class change, device transfer, departure, host/room cutoff as applicable; late reports remain valid only for original authorized intervals before closure. Pauses/buffering do not add intervals; a still-current segment may resume without changing content identity. Closing at a cutover prevents overlap between successive same-party device/content/billing segments. Distinct rooms still add independent duration.

All intervals pass one validated ingestion/deduplication path. `(playback_session_id, ordinal)` identifies each interval regardless of HTTP adapter; a request's ordinal is the first in its array and intervals[i] uses ordinal+i, never resetting per permit. Premium intervals contribute watch time with zero sponsored debit. Sponsored intervals require a reservation bound to that same immutable session/title and debit quota once. No later content or entitlement mutation rewrites an earlier session's class/title.

One open segment per `(partyId,accountId)` is enforced by partial unique index and serialized read-or-create under party/member/device authority. Concurrent different-key opens return the same matching segment. Close/open happens atomically at server cutover; historical segments for one party/account never overlap. Different parties can still overlap and add usage. Interval dedupe is not relied on to compensate for duplicate session identities.

## Reservation lifecycle

`ISSUED → PARTIALLY_SETTLED → SETTLED`; lost clients reach `EXPIRED_UNCERTAIN → RECONCILED`. Request retries return same reservation. At most one open chained permit per session plus its next renewal, with explicit non-overlap of authorized time. Reservations for concurrent sessions encumber different portions of account budget.

Consumed+outstanding invariant applies at a calculation instant. Historical usage naturally ages out; never delete an in-flight permit as a substitute for settling it. Refund only unused amounts that cannot still be consumed under a valid permit. Late duplicate settlement cannot resurrect a reclaimed budget or add a second charge.

## Authentication and purchases

Challenge: `ISSUED → VERIFIED` once, or `EXPIRED/LOCKED`; attempt count monotone. Sandbox purchase: `REQUESTED → SUCCEEDED` once via idempotency key. Entitlement version increments; future quota/host operations observe it. No real payment processor implied.

## Cleanup jobs

`ELIGIBLE → CLAIMED → DONE`, with retryable `FAILED`. Use bounded batches and a claim timeout. Logical access filtering always applies independently. Worker restarts cannot double refund quota, release a used cooldown, delete another room's chat, or extend retention.

## Invariants

| ID | Statement |
|---|---|
| INV-01 | Only creator or verified claimed invitee observes private active room state |
| INV-02 | Participant identities <=100 including creator |
| INV-03 | One current host device/epoch per party |
| INV-04 | One current guest device/epoch per party/account |
| INV-05 | Current account may have leases in different rooms |
| INV-06 | UsedAt never clears; used cleanup never releases seven-day restriction |
| INV-07 | Terminal/expired room never authorizes media/chat/admission |
| INV-08 | Accepted timeline command epoch/revision current, sequence strictly increases |
| INV-09 | Quota reservations cannot spend the same remaining allowance twice |
| INV-10 | One reservation interval contributes usage at most once |
| INV-11 | Confirmed SPONSORED duration <= reserved duration; all viewer intervals stay within recorded server-valid playing/authorization bounds |
| INV-12 | Chat events and state cannot cross party boundaries |
| INV-13 | Physical cleanup lag never prolongs access |
| INV-14 | Old cleanup never releases a newer creator reservation |
| INV-15 | Higher authorityVersion refreshes deadlines even when playback sequence is unchanged; older versions never regress state |
| INV-16 | A stalled/paused host cannot extend a PLAYING snapshot merely by renewing transport authority |
| INV-17 | All viewer classes generate validated intervals; only SPONSORED intervals consume account allowance |
| INV-18 | Interval/reservation content identity is immutable across late reports, content switches and entitlement changes |
| INV-19 | One open measurement segment per party/account; historical same-party/account segment time bounds do not overlap |

## Transaction/lock order

Local order for create/cancel/admit: creator guard row → party row → invitation/membership → device row. Obtain creator ID by non-authoritative lookup, then re-read under locks. All code paths use same order. Use serializable transactions or explicit row locking plus uniqueness checks; retry serialization/deadlock errors with bounded jitter and same idempotency key.

Quota operations lock the account quota row independently and do not hold party locks. Validate party/device authority before request and bind permit expiry to that validation. Do not nest remote account calls inside party transactions. Purchase entitlement changes share account transaction order; no lock inversion with party writes.

## Race outcomes to prove

- Two creates: one room, one cooldown; other conflicts or idempotent replay.
- Cancel versus first admission: cancel wins and admission fails, or admission wins and cancellation preserves cooldown.
- Expire versus admit: comparison at commit/authority point rejects `now >= expiresAt`.
- Two invitation claims: same account replay okay; other account denied.
- Two device transfers: one expected-epoch transition wins.
- Old-host command after takeover: fenced even if network arrival is later.
- Two quota reservations with one second left: total awarded <=one second.
- Settlement retry after crash: one ledger debit, one outbox effect.
- Cleanup of party A after party B creation: cannot clear B's guard.
