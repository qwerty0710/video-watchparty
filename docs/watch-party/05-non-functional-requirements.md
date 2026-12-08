# Non-functional requirements

All production SLOs below are **targets, not measured achievements**. Local correctness tests validate semantics; load tests report the actual environment. See [capacity analysis](15-capacity-cost-and-failure-analysis.md).

## Consistency and partitions

| ID | Operation | Guarantee | Unavailable authority behavior |
|---|---|---|---|
| NFR-C-001 | Creator eligibility/create/cancel-first-join | Serializable per creator + party transaction | Reject/retry; no duplicate creation |
| NFR-C-002 | Private roster/claim/admission | Strong within party authority; verified account binding | Deny unverified admission, never public fallback |
| NFR-C-003 | Host/device lease transfer and authority renewal | Linearizable ownership/authorityVersion; readiness pause committed before renewed snapshot | Existing bounded lease expires, then pause; no guest refresh from mere transport liveness |
| NFR-C-004 | Quota reservation | Strong per account, durable idempotency | Deny new permits; existing reserved slices expire |
| NFR-C-005 | Canonical playback | Ordered writes per party; monotonically fenced | Pause on authority expiry; snapshot after recovery |
| NFR-C-006 | Chat/presence/reactions | Eventual delivery; chat deduped/persisted, reactions best effort | Show degraded state, no media authorization bypass |
| NFR-C-007 | Analytics/notifications | Durable critical outbox + eventual idempotent processing | Backlog bounded and alerted; sample only noncritical telemetry |

CAP applies during a partition, not as a blanket CP/AP label for the entire app. Global account rules require one authoritative owner/consensus group; party operations need only their regional authority. A stale cache never creates new authorization after its bounded validity.

## Availability and latency

| ID | Capability | Target and definition |
|---|---|---|
| NFR-A-001 | Core create/admit/transfer/permit operations | 99.99% successful eligible requests/month, including dependencies; report each route and region separately |
| NFR-A-002 | Chat/reactions | 99.9% within supported capacity; accepted chat delivered or retrievable after reconnect |
| NFR-A-003 | Analytics ingestion | 99.9%; delayed core events replay via outbox; do not equate ingestion delay with playback outage |
| NFR-P-001 | Create | p95 <=500ms, p99 <=1s, excluding asynchronous email delivery |
| NFR-P-002 | Admission | p95 <=1.5s, p99 <=3s after verified auth; media startup separately measured |
| NFR-P-003 | Host command | p95 <=250ms, p99 <=750ms accepted command to connected guest receipt in supported region |
| NFR-P-004 | Late join | p99 <=5s from media-ready to <=2s drift; separately count startup failures/autoplay denial |
| NFR-P-005 | Device takeover | p99 <=5s including fencing and state fetch; excludes human action/autoplay |
| NFR-P-006 | Quota lookup/reserve | p95 <=200ms, p99 <=500ms, per-account serialized work |
| NFR-P-007 | Chat | p95 <=500ms, p99 <=2s accepted send to connected recipient |
| NFR-SYNC-001 | Drift | 99% of samples <=2s among ready playing clients; report excluded buffer/startup/authority states |
| NFR-SYNC-002 | Host loss | Pause by lease deadline <=5s after last successful renewal; app scheduling tolerance <=1s in local browser tests |
| NFR-Q-001 | Quota correctness | No double-spent reservations or duplicate usage; test randomized concurrent schedules |
| NFR-Q-002 | Deadline | Cooperative sandbox player stops within 1s of final authorized deadline; no universal anti-tamper guarantee |

Use UTC elapsed durations, monotonic timers for local elapsed measurement, database timestamps for cross-process authority. Local network profile baseline: desktop Chrome/Edge, <=100ms injected RTT, available sample media, no deliberate browser suspension. Measure impaired profiles separately. Do not hide transport/dependency failures from SLO error budgets; exclude invalid/unauthorized input while counting internally caused errors.

## Capacity and overload

- **NFR-SCALE-001:** design for 10M active parties and 1B participants; creation arrival assumption 10M/60s. Record party occupancy distribution separately from hard cap.
- **NFR-SCALE-002:** independently test creation, roster writes, notifications, joins, active sockets, controls, quota, analytics, reconnects.
- **NFR-SCALE-003:** no `contentId`-only partitioning of high-volume events. Partition by party/account or salted key; combine asynchronously.
- **NFR-SCALE-004:** preserve existing playback authority ahead of new creation; throttle with retry hints, jitter, per-tenant and per-cell bounds.
- **NFR-SCALE-005:** media goes through CDN/media path, not WebSocket or Watch Party application fan-out.

Overload order: sample optional telemetry → coalesce reactions → restrict chat rate/delay chat → queue/throttle new rooms/joins. Never drop quota/security/lifecycle audit decisions to make a dashboard appear healthy. Core outbox pressure must eventually bound new mutations rather than consume unbounded disk.

## Recovery, durability, deployability

- **NFR-R-001:** production multi-AZ quorum for acknowledged critical state, RPO 0 for a single supported AZ loss. Local single-node PostgreSQL is not proof of this.
- **NFR-R-002:** regional RPO 0 only if synchronous inter-region quorum/ownership guarantees are actually provisioned. Async regional replicas have nonzero RPO; do not promote them automatically into duplicate authority.
- **NFR-R-003:** production regional recovery design target <=2m, subject to quorum and authority re-establishment. A two-minute incident almost consumes a 99.995% monthly budget; 99.99% chosen instead.
- **NFR-R-004:** after failover pause until host/device/permit authority revalidated. No stale unexpired token accepted by newly independent authority.
- **NFR-R-005:** reconnect exponential backoff with full jitter, 0.5s base, 30s cap; snapshot rather than unlimited event replay.
- **NFR-R-006:** backward-compatible event/API versioning; draining deploys; retry idempotency across process restarts.

## Security, privacy, observability

- **NFR-SEC-001:** TLS in production; same-origin auth/CSRF protection; WebSocket Origin validation; HTTP-only session cookie; opaque high-entropy invite tokens.
- **NFR-SEC-002:** log no raw email, cookie, token, message text, or signed media URL; use pseudonymous correlations with expiry.
- **NFR-SEC-003:** payload/frame/rate bounds; per-account/per-party limits; no reliance on physical-device fingerprint for security.
- **NFR-RET-001:** identifiable analytics TTL 30d, no indefinitely retained per-user historical aggregate. Chat invisible at expiry and physical deletion target <=60s locally with retries.
- **NFR-OBS-001:** critical incidents visible <=2m in production; identify region/cell/service/client version; no per-user or party metric labels.
- **NFR-OBS-002:** quota invariants and authority conflicts alert immediately; analytics lag and deletion failure monitored separately. Universal validated viewing intervals include Premium sessions and immutable title/revision; never infer all watch time solely from quota debits.
- **NFR-TEST-001:** deterministic clock, reproducible seeds, real PostgreSQL concurrency tests, browser evidence, explicit negative-path tests.

## Local resource baseline

Target an ordinary development laptop with 16GB RAM and Docker Desktop; no fixed throughput promise before benchmarking. Default smoke: 10 rooms × 10 simulated participants; browser tests use 3–5 actual isolated contexts. A 100-participant-room socket test does not require 100 video decoders. Record CPU, memory, runtime, versions, and k6 script parameters for every published result.
