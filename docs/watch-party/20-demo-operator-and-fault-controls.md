# Demo operator and deterministic faults

The operator UI is an explicit sandbox tool for explaining behavior, not a user feature or production admin console. It must not hide implementation errors behind simulated success.

## Access and layout

Require `DEMO_MODE=true`, loopback binding, allowed Origin, local operator credential, and a visible SANDBOX watermark. Show scenario name, domain time, real elapsed time, demoRunId, backend health, and currently active failpoints.

Panels:

1. Scenario selector and explicit reset confirmation.
2. Parties: roster size, status, usedAt, createdAt, expiresAt, creator blockedUntil.
3. Devices: role, alias, current epoch, authority deadline, stale connections.
4. Playback: canonical content revision/sequence/anchor; observed guest drift/readiness.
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
| POST `/entitlement` | `{accountAlias,premium}` → synthetic versioned status change |
| POST `/quota/fixture` | `{accountAlias,remainingMs,confirmPaused:true}` → paused-only fixture reset, no active budget mutation |
| POST `/sessions/new` | `{accountAlias,role}` → local synthetic shortcut; labeled bypass of email flow |

## Clock semantics

Production clock never manipulated. Sandbox `DomainClock` controls lifecycle, cooldown, rolling history, retention. Monotonic transport/media timers remain real. Before domain advance, pause active timelines and invalidate sandbox authority/permits using run epoch. Reject backward advance; reset fixture for older time. Require fresh snapshot/permit before resume.

Show in UI: “Time advance invalidates active permits and pauses playback.” Thus the interview quota restoration/expiry demo does not claim real 30-day/24-hour soak testing.

## Fault catalog

| Name | Mechanism | Expected evidence |
|---|---|---|
| `host.transport.drop` | Drop host application frames/renewals, not just close cleanly | Lease expiry pauses guests; cutoff visible |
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

## Operator tests

TC-DEMO-001 verifies deterministic IDs/state across reset, new run IDs, rejected remote/no-key requests, no backward clock, no active quota fixture mutation, and no real-account data. TC-FAIL-* verify real consequences of faults. Each control must have a visible active indicator and reset path to avoid silently contaminating the next demo.
