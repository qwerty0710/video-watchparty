# Rolling allowance and concurrent parties

## Rule and calculation

Non-Premium accounts receive 86,400,000 playback milliseconds during the preceding 2,592,000,000 milliseconds (30 elapsed days). At time `T`, for validated **SPONSORED** intervals `[s,e)` (exclude Premium rows in the universal viewing ledger):

```text
windowStart = T - 30 days
consumed(T) = sum(max(0, min(e,T) - max(s,windowStart)))
available(T) = max(0, 24 hours - consumed(T) - outstandingReservations(T))
```

Overlap is summed **per session**, not unioned across sessions. Two rooms watched concurrently for one hour consume two hours. A physical browser/device classification never grants fresh account budget.

Usage means real elapsed playing content, not media seek distance or bytes downloaded. Premium playback, paused, buffering, disconnected, and expired-authority time is not confirmed sponsored usage. The sandbox has no ads. An uncertain lost client can temporarily encumber/reserve budget conservatively until safe reconciliation; surface reserved separately from confirmed consumed.

## Worked examples

| Scenario | Result |
|---|---|
| One 60m session | Consumed +60m |
| Two concurrent 60m sessions | Consumed +120m |
| A plays 10m, B plays 4m then buffers 6m | Confirmed +14m, not +20m |
| 10m remaining, two equally scheduled sessions | Approximately 5m each; no guarantee of equal division |
| 3s remaining, two simultaneous 5s requests | Combined awards <=3s; one may get all |
| Seek ahead 30m, play 10s | Consumed +10s |
| Play at 1.05x for 10s | Consumed +10s real playback time |
| 30d-old interval begins leaving window | Allowance returns continuously, proportional to overlap |
| Switch device in same party | Same balance, fenced old permit, no reset |
| Premium upgrade | Future playback unmetered; historical sponsored intervals remain until aged out |

For exact boundary test: historical usage `[T-30d-60s,T-30d+60s)` contributes 60s at T, 30s at T+30s, and 0 at T+60s.

Resume always recomputes the current window; a prior cached remaining balance is not authorization. Exact long-idle example: watch23h55m fromJan1 00:00, then stop29d23h56m untilJan31 23:51. Only4m of old usage remains, leaving23h56m available. After4m of resumed viewing, old usage is0/new usage4m, still23h56m; after5m, available23h55m. No full24h reset while new viewing continues. See TC-Q-011 and [the worked clarification](27-flow-clarifications-and-support-extensibility.md).

## Authority and reservation algorithm

Serialize mutations with `quota_accounts(account_id) FOR UPDATE`. Request identity includes account, party, device epoch, connection generation, content revision, and stable request ID. Validate current party/device authority before reserve; token deadline cannot exceed the authority/room deadline. Revalidate expected authority version at the local commit decision (or use an equivalent fenced proof at service boundaries): a queued request from a replaced device must not receive fresh authority. Keep lock ordering consistent with the state-machine document.

Every reservation binds an immutable playbackSessionId, contentId, contentRevision and SPONSORED billing class derived by the server. Reject arbitrary client title/class attribution. A new title or entitlement class creates a new measurement segment; do not repoint existing reservations. Common validated interval ingestion records **all** viewers, then applies this account-budget path only to sponsored intervals. Premium hosts/guests remain fully measured without requesting sponsored permits.

The playback session is the sole current segment for its party/account, created/read under party/device authority with a database uniqueness guard. Different request keys cannot create multiple active session IDs or overlapping permit chains for one player. Same-party historical segments close/open at non-overlapping cutovers, while another party remains independently billable.

```text
reserve(account, playbackSession, deviceLease, requestId, requestedMs):
  begin transaction
  lock account quota row
  if existing requestId: return original result subject to current validity
  expire/reconcile only reservations whose consumption cannot still occur
  compute exact rolling confirmed usage and remaining outstanding encumbrance
  notBefore = next server-assigned non-overlapping start for playbackSession
  grant = min(requestedMs, 5000ms, available allowance,
              party/host/device authority cutoff - notBefore)
  if grant <= 0: return structured quota/authority denial
  insert immutable session/content/class-bound reservation with bounded notBefore/validUntil and signed claims
  append quota.reserved outbox event
  commit
  return reservation/permit
```

`reservedMs` is not permission to play arbitrarily later: local permits cover short, server-timed playback windows. Renew ~1s before expiry, with jitter, using non-overlapping chained windows. Do not prefetch minutes of leases or issue two overlapping permits to one session. For the demo a session may have its current window and one next window; explicitly account for both. If the host lease is shorter, shorten permit and renew after host renewal.

Reservations for different sessions are disjoint **in budget**, even if their wall-clock windows overlap. A quota lock on one account does not lock unrelated accounts or room timelines.

## Settlement

Report intervals within server-issued reservation bounds, with monotonic ordinal and request ID. Clip/reject invalid intervals and overlapping duplicate ordinal coverage. Under account lock, move validated portion from outstanding to confirmed, preserving the invariant; do not count it in both totals.

The canonical report endpoint is `/playback-sessions/:id/intervals`; `/permits/:id/settle` is an adapter to the same service. Both use `(playbackSessionId, ordinal)` per interval and identical normalized content/range checks, so retrying through both cannot debit or emit watch time twice. Request ordinal is the first array ordinal, intervals[i] uses ordinal+i, and numbering continues across permits in one session. A sponsored batch must remain within one matching reservation. Finalize unused reservation amounts separately from session closure as specified in the contracts.

Original session/reservation identity is authoritative for delayed usage: A's report arriving after the room switches to B is still A. Clip it to A's server-recorded cutoff; reject time after cutoff. Premium upgrade similarly closes the sponsored segment and opens a zero-charge Premium segment at one server timestamp, preserving prior charges and avoiding overlapping same-party viewing segments.

Finalize unused budget when the client demonstrably relinquishes authority and authorization can no longer be consumed. With lost devices, wait until deadline plus bounded server skew before reclaiming. Device fencing prevents fresh operations, but cannot retract already buffered sample video in a modified client; do not pretend otherwise.

On crash with no trustworthy final report, conservatively settle the authorized window as uncertain usage until bounded reconciliation. This temporarily overcharges some buffering time; the UI and tests distinguish confirmed, reserved, and uncertain. A late trustworthy report can correct it once, within the original reservation bounds and retention window. Old-epoch final reports may settle only their original reservation; reject attempts to create new authority or charge another session. No late report can debit more than reserved or recreate expired grants.

Idempotency records survive process restarts. A repeated settlement returns prior totals; an identical request ID with different content conflicts. Never trust a client-declared earlier timestamp to put new use outside the 30d window.

## Exhaustion, restoration, upgrade

No new grant when available=0. Notify all account sessions of exhaustion; valid disjoint reservations finish at their own deadlines. Show quota state and keep chat available. Other sessions cannot starve the budget below zero. Fair allocation is best effort, not a product guarantee; record awarded milliseconds per request for audit.

When old usage ages out, recompute on reserve or balance read. A paused exhausted client can retry at a bounded interval (e.g. 30s) or use a computed next-restoration hint; do not hammer every second across the fleet. Require host still playing and authority valid before restart.

Premium status is checked/versioned at reserve. Upgraded users receive normal Premium session authorization, not unlimited sponsored permits. On downgrade, current-window history still applies. Host Premium loss pauses sponsorship separately from guest quota.

## Partition and timing guarantees

- Quota authority unavailable: deny new reservations; existing bounded permits expire.
- Database acknowledgement lost: same request ID returns prior reservation, never creates another.
- Notifications lost: player deadlines still stop cooperative clients.
- Browser clock altered: server timestamp/monotonic conversion avoids wall-clock dependence.
- Multiple active sessions: total reserved budget remains bounded regardless of notification delay.
- Local test target: <=1s cooperative-player overshoot beyond authorized deadline under supported browser profile.
- Do not claim a universal absolute 15s or 30s aggregate overrun. Buffering, suspended browsers, malicious clients, media access duration, and concurrent sessions affect enforceability.

Production anti-tamper enforcement must bind authorization to media/DRM session and constrain buffered/offline access. The browser demo's local media path cannot establish that guarantee.

## Production cost

Five-second nominal renewal at 1B non-Premium sessions implies approximately 200M reserve requests/s plus interval reporting; early renewal/deadline clipping may be higher. This is a deliberate local correctness choice, not a proven production configuration. Account sharding, batched owner processing, coalesced settlement and bounded permits may reduce load. Any production change must preserve disjoint spending and publish precision/availability tradeoffs.

## Required invariants/tests

TC-Q-001–010 cover exact overlap, additive usage, race overspend, bounded permits, unknown outcomes, exhaustion, restoration, upgrade, tampering, and common-route/adapter dedupe. TC-OBS-002–005 verify Premium/mixed measurement, immutable late title attribution and entitlement cutovers. Property test random sequences of starts/stops, retries, buffering, epoch changes, lost reports, and time advancement; consumed and outstanding never negative, no reservation settles twice, and grants never exceed account budget at decision time.
