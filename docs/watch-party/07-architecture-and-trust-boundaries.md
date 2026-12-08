# Architecture and trust boundaries

## Local topology

```mermaid
flowchart LR
  B[Host and guest browsers] --> G[One Go gateway: HTTP WebSocket and protected media]
  G -->|internal protobuf gRPC| C[One Go transactional core]
  C --> P[(PostgreSQL 17 authority and outbox)]
  G --> R[(Redis transient fan-out and presence)]
  P --> W[One Go worker]
  W --> K[Single-node Kafka KRaft]
  K --> W
  W --> M[Mailpit inbox]
  W --> H[(ClickHouse analytics)]
  O[Loopback operator UI] --> G
```

The approved deployment has one instance of each application service type. The transactional core holds party and account modules together to preserve atomic SQL decisions. The gateway uses internal gRPC, serves built React assets, and asks core before delivering every protected sample-media request. Video bytes never cross the party socket. Worker deliveries cannot authorize admission or playback. Redis contains transient state only.

Source layout: `cmd/{gateway,core,worker}`, `internal/{config,gateway,transport,core,db,worker,telemetry}`, `proto`, `gen`, `migrations`, `queries`, `apps/web`, `tests/e2e`, `tests/load`, `scripts` and `infra`. Node serves frontend tooling only. See [implementation](18-implementation-plan.md) and [framework/module decisions](28-framework-decisions-and-module-design.md).

## Current diagrams and recovery boundaries

The [implemented HLD with choices C1-C12](24-high-level-design-and-justification.md) and [data-flow diagram](30-data-flow-and-recovery.md) describe the current local stack, including the media generator and private worker analytics read path. Production evolution below remains a separate future design.

The host alone changes shared playback. Guests repair stale live manifests/mappings locally with bounded retry and seek to host program time; they never send host control commands or replace the shared live generation. Host refresh preserves guest measurement sessions while fencing the old host connection. Explicit transfer still fences old-epoch sessions. Content completion keeps host renewals, chat and next-title controls active until the room expires.

Product aggregates come from ClickHouse through the worker's private HTTP query service, proxied by the guarded core and gateway. PostgreSQL owns current authority, measurement ledger and pipeline receipts. The gateway serves protected HLS from the shared fixture volume after core authorization; no media bytes travel on the party socket.

## Logical services

| Boundary | Owns | Does not own |
|---|---|---|
| Identity adapter | Account/session, email verification, entitlement snapshot | Party control or billing processor |
| Party service | Creator eligibility, roster, admissions, lifecycle | Account quota |
| Device authority | Per-party account lease and host epoch | Hardware fingerprint |
| Timeline authority | Server-approved snapshot, ordering, content revision | CDN/video delivery |
| Playback measurement | Validated intervals for every viewer, immutable title/class segments, common dedupe; invokes quota only for sponsored intervals | Giving Premium viewers free quota records or deriving title from current room state |
| Quota service | Account lock, sponsored subset of interval ledger, reservations, settlement | Premium viewing measurement or party chat |
| Social service | Room messages, rate limits, reaction forwarding | Video synchronization |
| Outbox worker | Durable lifecycle/usage/conversion event publication | Authorization decisions |
| Retention worker | Logical expiry follow-up, erasure, safe quota cleanup | Extending expired access |
| Operator adapter | Sandbox scenario control and inspection | Production administrative access |

These are module boundaries across the three local Go processes; they do not require a separate deployment per domain module.

## Production evolution

Use account-routed quota/eligibility authorities and party-routed regional cells. Connect each participant to a nearby edge gateway; route host commands to the party authority and distribute snapshots to participant gateways. Every authority has a single fenced owner backed by a quorum. Never promote a stale replica into independently spending the same account allowance.

Separate account and party authority introduces a real saga boundary for party creation: reserve creator eligibility, create party durably, then confirm; failed/unknown outcomes use idempotent recovery and cannot release eligibility until absence/cancellation is proven. Local PostgreSQL can perform this atomically; document this difference before extracting services.

At extreme scale, gateway-local validated signed permits can reduce repeated reads. They cannot mint independent account budget. Disjoint budget reservations or a fenced owner remain necessary. Regional replication and latency costs must be measured.

## Admission flow

```mermaid
sequenceDiagram
  participant G as Guest
  participant I as Identity
  participant P as Party authority
  participant Q as Account quota
  G->>I: Verify invited email
  I-->>G: Authenticated session
  G->>P: Redeem token and admit device
  P->>P: Lock party, verify roster/expiry, set usedAt
  P-->>G: Membership, device lease, snapshot
  G->>Q: Request playback reservation
  Q->>Q: Lock account, calculate rolling budget
  Q-->>G: Bounded permit or quota denial
```

After admission, all viewers open server-bound measurement sessions; sponsored viewers additionally reserve quota. A common interval-ingestion service records both Premium and sponsored viewing, but only sponsored intervals call the account-budget path. Content/class segments are immutable, so late events never use the room's current title.

Admission can succeed even if quota fails. Do not hold the party transaction while performing media startup, email delivery, or remote quota calls.

## Authority handoff and asynchronous events

```mermaid
sequenceDiagram
  participant H1 as Old creator device
  participant A as Party authority
  participant H2 as New creator device
  participant G as Guests
  H2->>A: Explicit transfer with expected epoch
  A->>A: Lock lease, increment epoch, pause snapshot
  A-->>G: Paused snapshot with new epoch
  A-->>H2: Current lease and snapshot
  H1->>A: Delayed old-epoch PLAY
  A-->>H1: STALE_HOST
  H2->>A: New-epoch PLAY
  A-->>G: Accepted ordered snapshot
```

```mermaid
flowchart LR
  T[Domain transaction] --> S[(Authoritative rows)]
  T --> O[(Sanitized outbox)]
  O --> W[Retryable worker]
  W --> C[Idempotent consumer]
  C --> D[Dashboard and anonymous aggregates]
  T --> P[(Encrypted private email delivery)]
  P --> M[Mailpit worker]
```

Core domain state and outbox commit together; private email secrets never enter analytics. Worker restarts can duplicate delivery attempts, not logical event effects.

Notification delivery can be queued per recipient/channel (email or existing-platform in-app). At scale a party dispatch event can fan out asynchronously, while the creator shares the already-authorized link through personal chat immediately. Outbox ensures publication durability, queue smooths delivery load, and workers dedupe/retry independently. The frozen roster must exist before sharing; delivery is not enrollment and cannot set usedAt. See [delivery clarification](27-flow-clarifications-and-support-extensibility.md).

## Authority renewal and player readiness

The current host sends its latest HostMediaReport with every ~1.5s renewal. Under the party transaction, non-ready or paused intent commits canonical PAUSED before lease extension. Server publishes full party.authority with a fresh authorityVersion/deadline to **every** current viewer, even if command sequence did not change. Gateways may coalesce latest versions but cannot invent deadlines or treat WebSocket liveness as playing authority. This closes both false guest expiry and lost buffering-PAUSE gaps. Recovery to ready remains paused until explicit current-host PLAY. See [contracts](10-http-websocket-and-error-contracts.md).

## Failure behavior by dependency

| Failure | Existing guests | New operations | Recovery |
|---|---|---|---|
| Host transport lost | Pause by authority deadline | Host controls denied without lease | Explicit same-device resume or takeover, fresh snapshot |
| Redis down | Local authority can serve HTTP; fan-out degraded, guests stop at expired authority if updates unavailable | Avoid unbounded retries; show degraded social state | Reconnect/snapshot, no reliance on lost pub/sub |
| PostgreSQL down | Reserved permits/authority only until deadlines | No create/admit/transfer/reserve | Retry with same idempotency keys after health returns |
| Backend crash | Browser pauses on expired deadlines | Temporary outage | Restore PostgreSQL state, invalidate old owner leases, reconnect |
| Quota module fault | Stop at existing permit expiry | No new sponsored permits | Reconcile durable reservations then resume |
| Analytics worker down | Playback continues | Outbox buffers within bounded storage | Idempotent replay |
| Cleanup worker down | Expired access already denied | No revived rooms | Retry deletion and alert lag |
| Media feed down | Player buffers/errors; no confirmed usage | Room/chat may remain | Retry media and resync to host |
| Regional partition | Limited by valid ownership/permits | Fail closed for uncertain authority | Quorum-backed takeover only |

## Trust boundaries

- Browser claims, wall clock, playback events, device IDs, and content positions are untrusted inputs.
- HTTP auth and WebSocket handshake bind account identity; revalidate party/device epoch for commands.
- A valid invitation token still requires verified email/account binding.
- Quota settlement bounded by a server-issued reservation, sequence, content revision, and lease epoch.
- Media access requires a valid authorization decision; sample media cannot enforce production DRM.
- Operator routes require both demo mode and loopback transport; no public dashboard with real identities.
- Workers use restricted internal interfaces, not impersonated browser credentials.
- Use an allowlisted content catalog; never fetch arbitrary user media URLs from the backend.

## Deployment compatibility

Version HTTP paths and socket envelope. Add optional fields compatibly; treat unknown event types as resync hints rather than crashes. Drain old sockets with retry hints during deploys. Keep idempotency records durable across restarts. A mixed-version worker must not delete data using an older retention interpretation.
