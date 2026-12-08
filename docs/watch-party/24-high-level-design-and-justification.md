# Watch Party high-level design and choices

Updated 2026-12-08. This is the implemented local Go/React architecture. The one-instance-per-service rule remains in effect. The [previous production reference](24-production-reference-history.md) is historical context, not the active deployment plan.

[PNG diagram](diagrams/watch-party-high-level.png) · [SVG diagram](diagrams/watch-party-high-level.svg) · [Editable Excalidraw](diagrams/watch-party-high-level.excalidraw)

![Implemented high-level design](diagrams/watch-party-high-level.png)

## Deployment and trust boundaries

| Runtime | Instances | Responsibility and boundary |
|---|---:|---|
| Go gateway | 1 | Application HTTP/JSON, WebSockets, built React assets and protected sample HLS at localhost:8080. Internal gRPC client; no direct authority database access. |
| Go transactional core | 1 | Identity, Premium, invitations, lifecycle, device/host authority, timeline, social, media authorization, quota and common measurement. Internal gRPC core:9090; health :9091. |
| Go worker | 1 | SQL outbox publication, separate Kafka consumer groups, SMTP, ClickHouse ingestion/query, expiry and retention. Private HTTP worker:9092. |
| PostgreSQL 17 | 1 | Authoritative state, constraints, locks, ledger, outbox, delivery intent and consumer receipts. |
| Redis | 1 | Transient Pub/Sub, presence and rate controls; no durable host or quota authority. |
| Kafka | 1 | Single-node KRaft, one event partition; queued analytics and notifications, at-least-once delivery. |
| ClickHouse | 1 | Sanitized product events and bounded aggregate queries, outside authorization. |
| Mailpit | 1 | Local verification/invitation SMTP :1025, inbox localhost:8025. |
| FFmpeg media fixture generator | 1 | Synthetic VOD and rolling live HLS with program dates and an approximately 120-second DVR window; shared volume. |

These are nine long-lived containers in the default stack. Kafka ownership/topic initializers are one-shot jobs. Test/load jobs and the Prometheus/Grafana metrics profile are opt-in, not extra application replicas.

Only the gateway publishes application ingress. Core, worker and authority stores use the private Compose network. Gateway and explicitly selected local infrastructure dashboards also join the ingress bridge; published ports bind loopback. ClickHouse's local query endpoint is localhost:8123. Local HTTP/WS does not imply TLS; commercial hosting requires separately configured transport security.

The gateway authorizes every protected sample-media request through core and serves the permitted files from its read-only media volume. Video bytes return over HTTP, independently of the party WebSocket. Production CDN/origin/DRM integration is a future obligation.

## Highlighted decisions

IDs C1-C12 match the orange callouts in the diagram.

| ID | Choice | Reason and consequence |
|---|---|---|
| C1 | One gateway, core and worker; Docker Compose; Go backend and React frontend | Preserves the approved operational scope. Node is frontend tooling. No Kubernetes, replicas, autoscaling or automatic failover. A restart interrupts the affected single instance. |
| C2 | Party and account modules share PostgreSQL transactions | Admission, creator eligibility, device cutover and account spending require atomic decisions. Separate code responsibilities do not require a distributed transaction. Extracting account/party servers later would need explicit reservation and recovery protocols. |
| C3 | Commit before broadcast; transient Redis with snapshot/history recovery | A delivered control must already be accepted and durable. Redis loss cannot grant membership or invent authority. Bounded local queues/fallback limit degradation; consumers repair gaps from authoritative state. |
| C4 | Only the host controls the canonical timeline | Core validates host epoch, device/connection generation, readiness and entitlement. Sequence orders controls; authorityVersion refreshes deadlines independently. Renewals carry the latest host media report about every 1.5 seconds. READY does not independently resume a paused timeline. |
| C5 | Guests recover live playback locally | Manifest reload, bounded retry and seeking to the host's program timestamp affect only that guest's Shaka player. A guest never sends host.media or playback.command to repair DVR lag and cannot replace shared live generation. If the host's target has genuinely vanished from the source, the host must establish a new shared position. Permission and authority expiry still stop playback. |
| C6 | All viewers share validated measurement; only sponsored viewing debits quota | Immutable playback sessions bind title, revision, device and billing class. Premium viewing appears in popularity/group overlap with zero sponsored charge. Common session/ordinal dedupe prevents report adapters from charging/counting twice. |
| C7 | Transactional outbox -> Kafka -> worker sinks with receipts | State and event intent commit together. Kafka acknowledgement precedes outbox completion. Retries preserve event ID, original expiry and scenario generation. Consumers check SQL sink receipts; no globally atomic SQL/ClickHouse/SMTP transaction or exactly-once SMTP claim. |
| C8 | Aggregate-only operator dashboard backed by ClickHouse | Browser -> gateway -> guarded core proxy -> private worker query -> ClickHouse. PostgreSQL supplies pipeline status, not the product viewing aggregates. Eventual delivery, empty data, limits and failures remain visible. |
| C9 | Private encrypted notification intent is separate from sanitized analytics | No raw email, invitation secret or chat body enters the analytics envelope. Expiry/generation checks apply before sink effects and queries. Pseudonymized events remain subject to retention; pseudonyms are not irreversible anonymity. |
| C10 | Operator controls are explicit local sandbox operations | Demo mode, operator key, loopback and Origin guards protect the routes. Premium targets the exact normalized existing email. Destructive fixture preparation requires explicit UI consent. A scenario acknowledgement does not prove a correctness test passed. |
| C11 | Host refresh and content completion preserve room continuity | Same-device refresh fences the old host connection and closes its own measurement segment, preserving guest segments. Explicit host transfer still changes epoch and fences obsolete sessions. VOD completion clamps encoder padding to catalog duration; host renewals, chat and next-title controls continue. Room lifetime remains 24 hours, independently of content duration. |
| C12 | Modular code and independent verification evidence | Transport, core transactions, sink adapters, browser domain logic and rendering have focused ownership. SOLID is applied at real boundaries rather than through a wrapper for every SQL statement. Local tests/load observations do not establish production capacity. |

## Framework-specific decisions

Full reasons, alternatives and source-module ownership are in [document 28](28-framework-decisions-and-module-design.md); pinned versions are in go.mod/go.sum, package-lock.json and Compose image digests.

| Area | Selected framework / library | Implementation decision |
|---|---|---|
| Public HTTP and sockets | net/http, chi, coder/websocket | Standard handlers, bounded input, cancellation and explicit Origin/device proof. A live socket cannot extend domain authority. |
| Internal RPC | grpc-go, Protocol Buffers, Buf | The current bridge carries bounded public JSON bytes and selected metadata. It preserves public integer fields, error bodies and version semantics rather than reinterpreting them through protobuf JSON. |
| SQL | pgx/pgxpool, sqlc, Goose | Explicit transaction/lock-sensitive SQL, generated access where appropriate, versioned migrations. External sink I/O stays outside domain transactions. |
| Transient and durable transport | go-redis, franz-go | Redis handles recoverable fan-out; Kafka handles durable queued work after SQL commit. Neither owns admission or quota. |
| Analytics | clickhouse-go | Generation/expiry filters, replay/correction selection and bounded reads. Queries fail visibly when limits are exceeded. |
| Browser | React, TypeScript, Vite, React Router | Go gateway serves the build. Feature components delegate protocol/player lifecycle to focused hooks/modules. |
| State and UI | TanStack Query, Tailwind, shadcn-style/Radix primitives, Recharts | Server cache refreshes after entitlement changes and window focus. Charts show actual aggregates and explicit loading/error states. |
| Playback | Shaka Player, generated HLS/FFmpeg | Program-date mapping and local correction; player retained across allowance renewal. No production DRM guarantee or revocation of already buffered bytes. |
| Diagnostics | slog, OpenTelemetry, Prometheus | Bounded labels and trace context; optional Prometheus/Grafana profile. Product analytics is a separate pipeline. |
| Verification | Go unit/integration/fuzz/race, Vitest, Playwright, k6 | Domain invariants plus real multi-browser media tests and parameterized local stress. Passing one layer is not evidence for another. |

## Data paths and failure behavior

The [data-flow document and diagram](30-data-flow-and-recovery.md) expand three paths: transactional controls, host/guest/media recovery, and asynchronous notification/analytics delivery.

PostgreSQL failure blocks new authority and quota decisions. Existing permissions end at their recorded deadlines. Redis loss degrades delivery and is repaired from snapshots/history. Kafka, ClickHouse or SMTP outages accumulate retryable work without changing room admission; bounded backlog protection may reject additional work. Worker cleanup lag cannot extend access because request/media gates enforce expiry.

Guest trouble does not pause the host. If the host becomes unavailable or stops renewing valid authority, guests still stop at the authority deadline. “Always follow the host” means a guest cannot rewrite the host timeline; it does not bypass access, quota or liveness checks.

## Evidence and production boundary

Current implementation evidence is in [document 22](22-handoff-status-and-verification.md). Recent regression artifacts include playback-recovery-final-browser.txt and playback-recovery-core-race.txt under artifacts/. They cover host refresh, chat, content completion and guest live catch-up. This documentation-only update does not rerun those application suites.

The billion-connection/10-million-room target remains a separate [capacity analysis](15-capacity-cost-and-failure-analysis.md). No production fleet, failover, commercial DRM or new production capacity result is delivered here. Creator-management UI and expanded capacity profiling remain outstanding work.

The [historical production reference](24-production-reference-history.md) preserves earlier cell/shard/CDN discussions and its original editable drawing. Those proposals do not change the approved single-instance deployment.

## Editing the diagrams

Open the .excalidraw sources in Excalidraw; shapes, text and connectors are native elements. SVG and PNG are matching previews. The reproducible source is [scripts/render-architecture.mjs](../../scripts/render-architecture.mjs); run `node scripts/render-architecture.mjs` from the repository root with the installed Playwright browser. It validates IDs, bindings, canvas bounds and text fit before rendering. Changes made directly in Excalidraw must also be reflected in the renderer to survive regeneration.

