# Demo operator and deterministic faults

The operator UI is an explicit sandbox tool for explaining behavior, not a user feature or production admin console. It must not hide implementation errors behind simulated success.

## Access and layout

Require `DEMO_MODE=true`, loopback binding, allowed Origin, local operator credential, and a visible SANDBOX watermark. Show scenario name, domain time, real elapsed time, demoRunId, backend health, and currently active failpoints.

Panels:

1. Scenario selector and explicit reset confirmation.
2. Parties: roster size, status, usedAt, createdAt, expiresAt, creator blockedUntil.
3. Devices: role, alias, current epoch, authority deadline, stale connections; each guest's accepted authorityVersion/deadline.
4. Playback: canonical content revision/sequence/anchor, authorityVersion, last host mediaSequence/readiness; observed guest drift/readiness. Inspect immutable viewer session title/class and measured versus charged duration.
5. Quota: account confirmed/reserved/uncertain/available, active reservations per party.
6. Events: bounded recent event list with redacted correlation IDs.
7. Fault controls and cleanup/outbox lag.

Do not expose raw token/email/message/secret fields in diagnostic tables. Alias identities are sufficient. Signed-in owner can separately read invitation email in Mailpit.

## Operator API (local only)

Under `/api/v1/demo/operator`, require `X-Demo-Operator-Key`. Read routes also protected. No arbitrary SQL/JavaScript execution.

| Method / route | Body/result |
|---|---|
| GET `/state` | Current scenario/time/health/aliases/authority/quota summaries |
| POST `/scenario` | `{name,confirmReset:true}` → reset dedicated demo data, return new run ID |
| POST `/clock/advance` | `{milliseconds,reason}` → forward-only time update, authority invalidation, refresh snapshots |
| POST `/faults` | `{name,enabled,partyId?,latencyMs?}` → validated allowlisted failpoint |
| POST `/workers/run` | `{worker:'outbox'|'expiry'|'retention'}` → run one bounded batch, return counts |
| POST `/entitlement` | `{email,premium}` or `{accountAlias,premium}` (exactly one target) → synthetic versioned status change |
| POST `/quota/fixture` | `{accountAlias,remainingMs,confirmPaused:true}` → paused-only fixture reset, no active budget mutation |
| POST `/sessions/new` | `{accountAlias,role}` → local synthetic shortcut; labeled bypass of email flow |

## Clock semantics

Production clock never manipulated. Sandbox `DomainClock` controls lifecycle, cooldown, rolling history, retention. Monotonic transport/media timers remain real. Before domain advance, pause active timelines and invalidate sandbox authority/permits using run epoch. Reject backward advance; reset fixture for older time. Require fresh snapshot/permit before resume.

Show in UI: “Time advance invalidates active permits and pauses playback.” Thus the interview quota restoration/expiry demo does not claim real 30-day/24-hour soak testing.

## Fault catalog

| Name | Mechanism | Expected evidence |
|---|---|---|
| `host.transport.drop` | Drop host application frames/renewals, not just close cleanly | Lease expiry pauses guests; cutoff visible |
| `host.pause.drop` | Drop immediate host PAUSE/host.media frames only; keep actual renewal reports | Host buffering still commits PAUSED on next reported renewal; READY alone does not resume |
| `authority.delivery.reorder` | Deliver older authorityVersion after a newer same-sequence snapshot | No deadline/PLAYING regression; full later snapshot repairs missed pause |
| `measurement.delivery.delay` | Hold a valid old-title interval until next content starts | Original immutable title/class retained; server cutover enforced |
| `playback.delivery.delay` | Delay outgoing control snapshots by fixed ms for selected guest | Drift/resync behavior, no altered canonical order |
| `playback.delivery.reorder` | Deliver captured older snapshot after newer | Stale sequence ignored |
| `quota.renewal.fail` | Quota module returns 503 before issuing new grant | Existing permits end; no new debit/grant |
| `quota.ack.drop` | Commit reservation then suppress response once | Retry same ID returns original reservation |
| `outbox.pause` | Pause worker only | Backlog grows, core transactions continue |
| `retention.pause` | Pause deletion worker only | Expired content inaccessible before physical delete |
| `media.unavailable` | Return temporary media error for selected sample source | Buffer/error state, no confirmed playback while stopped |
| `live.discontinuity` | Restart generated live process/timeline | Revision/mapping resync |

Real PostgreSQL/Redis/container outages are operated through named Compose commands, not mislabeled module failpoints. UI instructions may guide owner; do not execute arbitrary shell commands from a browser. Reconnect storm load script creates synthetic sockets and records actual throughput.

## Scenario recipes

- **Privacy:** welcome → outsider opens copied link → inspect denied admission and unchanged usedAt.
- **Cleanup race:** unused fixture → concurrent cancellation/admission test runner → inspect winner and guard.
- **Transfer:** active VOD → drop host → take over on creator's other context → old host sends delayed command → rejection.
- **Concurrent quota:** two host rooms + guestA contexts → remaining10s → play both → inspect combined consumption/expiry → chat still active.
- **Rolling restore:** rolling fixture paused → inspect old interval contribution → advance30s then30s → compare exact balance.
- **Expiry:** expiry fixture → advance10s → history inaccessible → run retention → zero message rows.
- **Analytics resilience:** pause outbox → join/play/purchase → resume → one counted event each.
- **Healthy authority:** steady-authority → no controls60s → current-version deadlines advance for both entitlement classes → drop renewals and inspect cutoff.
- **Lost buffering pause:** lost-buffer-pause → host player stalls, immediate PAUSE/host.media dropped → renewal repeats BUFFERING → all guests paused → READY still requires explicit PLAY.
- **Universal metrics:** premium-metrics → two Premium viewers60s → 120 viewer-seconds/60s overlap with zero debit.
- **Immutable title:** title-switch-late → A10s then B5s → flush delayed A report → A/B totals remain10s/5s.

## Operator tests

TC-DEMO-001 verifies deterministic IDs/state across reset, new run IDs, rejected remote/no-key requests, no backward clock, no active quota fixture mutation, and no real-account data. TC-FAIL-* verify real consequences of faults. Each control must have a visible active indicator and reset path to avoid silently contaminating the next demo.

## Implemented dashboard cards

Open `/operator` and unlock with the local `OPERATOR_KEY`. The Product analytics section reads the protected `GET /api/v1/demo/operator/analytics` route through the gateway/core/worker to ClickHouse. It displays confirmed Premium/sponsored viewing, unique viewers, group overlap, sponsored debit, simulated purchase counts, content popularity, UTC-day trends and current pipeline backlog. It filters the current sandbox generation and unexpired events. An empty or failed pipeline is shown explicitly; a scenario fixture does not manufacture watch time.

Service corner cases offers four reversible, global fault cards:

- Delayed analytics delivery: pause outbox publication, perform actions, observe pending events, restore delivery and observe one aggregate effect per event.
- Quota service unavailable: reject new sponsored grants; observe permit expiry, preserve chat, restore and retry playback.
- Host connection lost: drop host traffic/renewals, observe the authority deadline and guest pause, restore and explicitly resume.
- Media delivery failure: fail protected media requests; buffered media can continue until exhausted, then observe buffering and stopped measurement.

Each card exposes Simulate and Restore service with actual server state. The advanced fault selector remains available for party-scoped testing. These controls change behavior across the local sandbox and should be restored after a test.

Four reset-gated boundary cards prepare Expired room, Last ten seconds of quota, Full invitation roster and Premium viewing measurement. Consent explicitly states that data is cleared and sessions revoked. Expired room additionally advances the domain clock by 11 seconds and runs expiry; the other recipes require the browser interactions described on their cards. The prepared room ID is shown so separate alias sessions can join it. Use the existing clean-start reset to return to an empty demo.

Browser automation for these controls is in `tests/e2e/analytics-scenarios.spec.ts`. Run against the isolated Compose project on 8081, with its Mailpit on 8026, so fixture resets do not erase the owner's manual demo on 8080.


## Premium identity targeting

Premium access is separate from synthetic alias sign-in. Its email field defaults to the signed-in account and the response identifies the exact normalized email changed. Only existing verified email identities in this local demo are eligible. The operator route retains demo/key/loopback/Origin checks and the original versioned entitlement transaction; supplying both email and alias is rejected. Alias-based API callers remain supported.

The seed alias hostA belongs to host.a@example.test. Email sign-in as hostA@example.test normalizes to hosta@example.test, a different identity because punctuation is preserved. New-account display names use the normalized local part, so the header can show hosta. Changing Premium for the alias cannot upgrade that separate email account.

After a Premium change, the operator refreshes the signed-in account query, and focusing the app always refreshes account state. No backend eligibility or creation cooldown check is bypassed. Browser regression: tests/e2e/premium-access.spec.ts verifies the disabled non-Premium button, email-based upgrade, immediate eligibility refresh and successful invitation creation.
