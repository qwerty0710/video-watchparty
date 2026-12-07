# Architecture and trust boundaries

## Local topology

```mermaid
flowchart LR
  B[Host and guest browser contexts] --> W[React web app]
  W --> A[Fastify HTTP and WebSocket authority]
  A --> P[(PostgreSQL)]
  A --> R[(Redis ephemeral fan-out)]
  A --> M[Mailpit inbox]
  O[Loopback operator UI] --> A
  B --> V[Local VOD and live HLS media]
  P --> J[Outbox and cleanup workers]
  J --> D[Analytics aggregates and dashboard]
```

One Node backend process owns the local party state and workers, but all important authority survives in PostgreSQL. Redis routes ephemeral notifications, not source-of-truth leases or quota. React uses the same-origin `/api/v1` and `/ws` paths through Vite's development proxy. Media is served over HTTP separately; video bytes never cross the party socket.

Suggested layout: `apps/web`, `apps/api`, `packages/contracts`, `packages/domain`, `db/migrations`, `tests/integration`, `tests/e2e`, `tests/load`, `scripts`, `infra`, `media/generated`. Package ownership and exact work units are in [implementation](18-implementation-plan.md).

## Logical services

| Boundary | Owns | Does not own |
|---|---|---|
| Identity adapter | Account/session, email verification, entitlement snapshot | Party control or billing processor |
| Party service | Creator eligibility, roster, admissions, lifecycle | Account quota |
| Device authority | Per-party account lease and host epoch | Hardware fingerprint |
| Timeline authority | Server-approved snapshot, ordering, content revision | CDN/video delivery |
| Quota service | Account lock, interval ledger, reservations, settlement | Party chat |
| Social service | Room messages, rate limits, reaction forwarding | Video synchronization |
| Outbox worker | Durable lifecycle/usage/conversion event publication | Authorization decisions |
| Retention worker | Logical expiry follow-up, erasure, safe quota cleanup | Extending expired access |
| Operator adapter | Sandbox scenario control and inspection | Production administrative access |

These are module boundaries in the local backend, not a requirement to deploy nine services.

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

## Failure behavior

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
