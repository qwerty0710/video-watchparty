# Active Go technology stack and frameworks

The owner replaced the earlier Node backend decision with three Go services, one instance of each, and a React browser. [Document28](28-framework-decisions-and-module-design.md) records module responsibilities and tradeoffs. Product/privacy/quota/retention requirements remain unchanged.

| Concern | Selected framework/library | Why and boundary |
|---|---|---|
| Gateway HTTP | chi | Explicit HTTP/JSON routes and middleware; public app surface only |
| WebSocket | coder/websocket | Existing raw JSON envelope with bounds, Origin and admitted device proof |
| Internal RPC | grpc-go + Protobuf + Buf | Gateway/core typed internal contract; no public RPC listener |
| PostgreSQL | pgx + sqlc + Goose | Explicit transactions/locks and generated SQL access; schema constraints remain authoritative |
| Redis | go-redis | Transient fanout/presence/rate data; never grants host/device/quota truth |
| Durable events | PostgreSQL outbox + franz-go Kafka | Domain transaction owns intent; one KRaft node buffers at-least-once publication |
| Analytics | clickhouse-go + ClickHouse | Replacing event IDs, `FINAL` reads, original-expiry TTL; dedupe corrections before aggregation |
| Notifications | Go SMTP + Mailpit | Encrypted short-lived private payload table, stable Message-ID, bounded retry; no real provider |
| Browser | React19, TypeScript, Vite, React Router, TanStack Query | Private app state; realtime authority separately validates epoch/version |
| UI/charts | Tailwind/shadcn and Recharts | Accessible source-owned components and readable business views |
| Player | Shaka Player + native video APIs | Actual HLS VOD/live, readiness, seek and drift control; player does not decide authority or charge |
| Media fixtures | FFmpeg7.1 container | Synthetic H.264/AAC, VOD120s/180s, live2s segments/120s DVR; private volume |
| Operations | slog, Prometheus, OpenTelemetry | Bounded metrics and sanitized correlations; optional exporters cannot block playback |
| Tests | Go testing/race, Vitest, Playwright, k6 | Domain/transaction, frontend, decoded media and measured load evidence remain separate |
| Local delivery | Docker Compose, multi-stage Go1.27.4/Node24.13.1 build | One gateway/core/worker each; Node serves frontend build tooling only |

PostgreSQL17.6, Redis7.4.5, Kafka4.0.0, ClickHouse25.3.2.39 and Mailpit1.27.8 are pinned with public-registry-verified image digests in Compose. Optional Prometheus3.7.3/Grafana12.2.1 and k6 1.3.0 are similarly pinned. Go module and npm lockfiles record resolved dependencies; generated protobuf/sqlc source is committed as source artifacts when commits are authorized. Container availability checks do not prove runtime compatibility or successful deployment.

Workers use focused publisher, consumer, notification, analytics and maintenance modules. Each sink has its own Kafka consumer group and PostgreSQL receipt key. Receipt commit follows successful sink effects; failure retries committed offsets. SMTP cannot atomically commit its acknowledgement with PostgreSQL, so duplicate mail is possible in that crash window despite stable identity. ClickHouse `ReplacingMergeTree` plus `FINAL` protects event counts from retry inserts. Notification success cannot create membership or grant playback.

Keep secrets purpose-derived, ciphertext short-lived and payload properties allowlisted. HMAC account/party/session identifiers before analytics storage, retain original expiry on replay and filter expired rows immediately even while physical TTL/deletion lags. Preserve immutable segment title/class and universal Premium+sponsored intervals; sponsored quota accounting is a separate effect.

No framework supplies correctness automatically. The account lock, creator guard, epoch/version fencing, immutable intervals, validated media permits and explicit tests remain application responsibilities. Three single instances provide no failover and do not validate the10-million-room target. Customer-care restoration, real checkout, commercial DRM/CDN and production identity integrations remain deferred boundaries.

---

## Historical TypeScript selection (superseded backend and player choices)

This prior framework review is preserved as design history. Its Fastify/Node/pg/Nodemailer/HLS.js selections and one-backend deployment are superseded by the active table above; its product and correctness cautions remain applicable.
# Selected frameworks and technology stack

**Decision:** use a TypeScript React SPA and a modular Fastify backend, with PostgreSQL authority and Redis transient delivery. This finalizes the framework choices for the existing local-demo implementation plan; it does not implement or install them. Product rules, corrected protocols and production targets remain unchanged.

Read with [the HLD](24-high-level-design-and-justification.md), [review corrections](25-design-review-corrections.md), and [implementation plan](18-implementation-plan.md).

## 1. Backend approach

| Approach | Suitability | Decision |
|---|---|---|
| React SPA + Fastify | Explicit HTTP/WebSocket contracts, direct transaction ownership, small domain modules | Selected; fits the existing TypeScript plan and local demonstration |
| React SPA + NestJS | Useful when a large team needs extensive dependency-injection/module conventions | Additional framework conventions are unnecessary for the current module count; reconsider if team structure demands them |
| Next.js full stack | Useful for public rendering, SEO and server-rendered product pages | The private player/operator app needs long-lived realtime connections and no public SEO; keep the API and player lifecycle explicit |

Local deployment remains one backend with separate modules and background worker loops. Extract gateway/account/party processes only after measured load requires it. This is an architectural choice within the already-agreed TypeScript direction, not a language/platform migration.

## 2. Application frameworks and libraries

| Concern | Selected choice | Why / exact role |
|---|---|---|
| Runtime | Node.js 24 LTS + TypeScript strict mode | Matches the inspected runtime, shares types across browser/API/tests, and supports the existing toolchain |
| Frontend | React 19 + Vite | Build the private player, chat, host controls and operator views as a SPA; quick local startup and straightforward Playwright contexts |
| Routing | React Router (`react-router-dom`) | Explicit invitation, verification, party and operator routes without building routing logic |
| HTTP server state | TanStack Query | Handles request lifecycle, retries and cache invalidation for HTTP metadata; canonical realtime authority is still separately validated by epoch/version |
| UI and styling | Tailwind CSS + shadcn/ui | Source-owned, accessible dialogs/tabs/forms and readable responsive demo screens; generate only components actually used |
| Business charts | Recharts | Content-interest/watch-time/funnel charts inside the React operator dashboard; no custom chart engine |
| API server | Fastify 5 | Schema validation, request hooks, structured logging and explicit lifecycle control with a small module surface |
| Realtime transport | `@fastify/websocket` / `ws` | Implements the agreed JSON WebSocket envelope directly with the same identity hooks; supports host reports, party.authority, chat and snapshot recovery |
| Runtime contracts | Zod 4 + `fastify-type-provider-zod` | Shared runtime validation and inferred types for HTTP/socket payloads; reject malformed frames at the backend trust boundary |
| API exploration | `@fastify/swagger` + `@fastify/swagger-ui` | Generate HTTP documentation from the same schemas for debugging and interview walkthrough; local/dev access only |
| Cookie/security integration | `@fastify/cookie`, `@fastify/csrf-protection`, `@fastify/helmet` | Use established cookie/CSRF/header handling around the documented DB-backed sessions and Origin checks |
| Local media/static serving | `@fastify/static` | Serve generated sample MP4/HLS and the built SPA where needed; Vite proxies during development |

The shared contract package owns Zod schemas/types. Server resolves identity, entitlement, immutable content/class and authority; clients never grant those by sending typed fields. Browser state uses React hooks/reducers; the timeline/authority/clock logic is a separately tested TypeScript module. A query cache, UI component library or socket library cannot decide which host epoch is valid.

Use TanStack Query for HTTP state, not per-frame playback timing. The current snapshot/authority version is owned by the realtime playback module; old HTTP responses cannot overwrite a newer socket snapshot. Apply the same version guard regardless of transport.

## 3. Persistence, caching and background work

| Concern | Selected choice | Why / limits |
|---|---|---|
| Authoritative storage | PostgreSQL 17 | Transactions, SELECT FOR UPDATE, uniqueness, partial indexes, interval math and outbox durability directly support the corrected invariants |
| SQL client | `pg` (node-postgres) | Explicit parameterized SQL makes lock ordering, conditional writes and race behavior visible; no ORM is needed for this schema |
| Migrations | `node-pg-migrate` | Versioned, repeatable SQL migrations; preserve the proposed SQL-first migration structure and document the runner's SQL format |
| Transient delivery | Redis 7.4 + Node `redis` client | Pub/Sub, presence/routing TTLs and atomic distributed domain rate counters; no durable host/quota truth in Redis |
| Jobs | PostgreSQL transactional outbox + bounded Node workers | Domain change and event intent commit together; workers claim batches using SKIP LOCKED/claim leases and consumers dedupe |
| Scheduling | Injected DomainClock + native worker timers | Supports deterministic expiry/retention tests and operator time travel without adding a second scheduling system |

Do not add Prisma, an independent Redis job queue, or a generic workflow framework to implement these local tasks. The code needs explicit transaction semantics and already has a durable outbox. A future queue is justified only by measured independent consumer/backlog needs, not by the presence of background jobs.

Lock/fencing, one-open-session uniqueness, report adapter dedupe, immutable content attribution, and account-budget correctness remain application/database responsibilities. Redis Pub/Sub and framework auto-reconnect do not provide these guarantees.

## 4. Media, identity and email

| Concern | Selected choice | Why / boundary |
|---|---|---|
| Player | Native HTMLVideoElement + HLS.js | Actual browser playback with program timestamps/DVR for live and normal VOD seeking; native APIs expose readiness/advancement |
| Fixtures | FFmpeg | Generate synthetic licensed-by-construction patterns/audio and a local timestamped HLS feed; record version/output hashes |
| Email client | Nodemailer SMTP | Real local email delivery behind the identity/invitation adapter, independent of a paid provider |
| Local inbox | Mailpit | View invitation and verification emails during tests/demo without sending externally |
| Identity | Existing documented passwordless email adapter, Node crypto, DB-backed sessions | Demonstrates verified invite identity, single-use codes and revocation locally; production consumes the existing platform identity/entitlement service |

HLS.js does not synchronize guests automatically. Implement the server anchor, authorityVersion, HostMediaReport and drift rules from document11. Seek changes media position, not content identity or elapsed charge. No WebRTC/peer-to-peer media or separate video-player framework is needed for the agreed feature set.

Do not introduce a second production identity provider, real checkout service, commercial DRM integration, or external streaming URL as a dependency of the local demo. Real media enforcement remains a production integration obligation, not a property of the chosen player.

## 5. Observability

| Tool | Use |
|---|---|
| Pino through Fastify's logger | Structured request/error logs, correlations and secret/chat/email redaction |
| `prom-client` | Bounded counters/histograms/gauges for drift, authority renewal, join latency, quota, backlog and erasure lag |
| OpenTelemetry API/Node SDK | Instrument HTTP/socket-command/DB/worker boundaries and propagate sampled trace context; export only to configured local or future approved collector |
| PostgreSQL aggregates + React/Recharts | Canonical business dashboard from all validated viewer intervals and deduped domain events |
| Prometheus + Grafana | Optional local `metrics` Compose profile to scrape/inspect operational metrics; core demo must also explain behavior through its operator dashboard |

This distinguishes business observability from infrastructure monitoring. Premium and sponsored viewing both enter the canonical measurement service; quota debits are a subset, not the source of all watch time. Never use user/party IDs as metric labels, or collect raw token/email/chat payloads in traces/logs.

OpenTelemetry exporters must be optional/non-blocking; an absent collector cannot stop the player. The metrics profile does not require an account or external telemetry SaaS. Production trace storage is not selected or provisioned by this document.

## 6. Test, build and local tooling

| Tool | Purpose |
|---|---|
| Vitest | Pure timeline/quota/clock tests and integration tests using Fastify inject/HTTP against real PostgreSQL/Redis |
| fast-check | Randomized lifecycle, authority ordering and concurrent quota invariant sequences |
| Playwright | Isolated host/guest browser contexts, actual video/seek/readiness behavior, invite flow and operator regression |
| k6 | Creation/join/socket/reconnect/quota-contention profiles; publish actual local envelope, never infer billion-user proof |
| Docker Compose v2 | PostgreSQL, Redis, Mailpit and isolated test services; optional metrics profile |
| npm workspaces | Web/API/shared contracts/domain packages with one lockfile; no extra workspace orchestration framework |
| `tsx` | Development backend/scripts runner with TypeScript; build server with tsc for a plain Node production entrypoint |
| TypeScript compiler + ESLint | Type and correctness/style checks; do not conflate transpilation success with runtime schema validation |

Use Compose for real dependency integration tests instead of adding another container orchestration library. Keep Playwright/browser/media compatibility verification in setup: a socket-only pass does not prove H.264/AAC decoding, live DVR mapping, or autoplay behavior.

## 7. Version and dependency policy

Selected target families: Node24, React19, Fastify5, Zod4, PostgreSQL17, Redis7.4, Compose2. These are deliberate supported baselines, not claims about the newest release on today's registry. Other package versions are resolved to mutually compatible supported stable releases during scaffolding; verify Fastify/plugin/Zod peer ranges together.

Record exact npm versions in package-lock.json, use npm ci afterwards, and pin container image versions/digests when preparing the implementation. Generated shadcn components and migrations belong in source control. Do not use unbounded latest container tags or invent a lockfile/digest without actually resolving it.

No package installation, registry compatibility probe, security scan or framework benchmark has run in this documentation task. The initial environment inspection found Node24/npm11 and no Docker on PATH; recheck before implementation. Use npm.cmd on Windows as described in the runbook.

## 8. Production evolution

Start with these domain boundaries and the local modular backend. Production may extract gateway/account/party/worker processes and provision synchronous fenced authority shards, a CDN/DRM integration, a durable event stream such as Kafka, and an analytics store such as ClickHouse. Those additions need independent sizing, cost and correctness evidence. They are not required local framework dependencies.

No framework choice solves the full-target traffic automatically: nominal sponsored reserve traffic approaches198M/s and all-guest authority freshness approaches660M deliveries/s under current assumptions. Preserve correctness while measuring sharding, coalescing and proof distribution. Rewrite a gateway in another language only if profiling demonstrates the existing process/runtime is the limiting factor.

## 9. Handoff implications

Task1 scaffolds this stack and verifies package peers. Task2 adds SQL migrations/constraints. Tasks3–11 implement existing domain contracts, player/UI, telemetry and workers without changing product scope. Task12 records actual builds/tests/demo evidence. The [implementation plan](18-implementation-plan.md) remains the work order; this document resolves library choices rather than authorizing immediate application implementation or deployment.
