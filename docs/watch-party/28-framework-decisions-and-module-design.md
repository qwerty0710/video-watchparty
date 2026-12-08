# Framework decisions and modular design

Status: implementation decisions for the approved Go plan. Recorded 2026-12-08. This supplements the requirements; it does not replace them. Dependency versions are pinned by go.mod/go.sum, package-lock.json and Compose image digests. Runtime evidence belongs in document 22.

## Deployment and responsibility boundaries

Exactly one gateway, one transactional core and one worker run in Compose. Only the gateway exposes application ingress. PostgreSQL, Redis, Kafka, ClickHouse and Mailpit are supporting services. There are no replicas, Kubernetes resources or automatic failover. This topology demonstrates local behavior; it does not establish the production scale target.

The core keeps party authority and account quota within the same PostgreSQL transaction boundary. Splitting those responsibilities into independently deployed services would require distributed coordination for admission, device replacement and spending. They remain distinct source modules inside the core.

| Decision | Choice and reason | Consequence / alternative |
| --- | --- | --- |
| HTTP | net/http with chi v5; explicit routes, middleware and standard handlers | Business rules remain outside routing; no backend Node runtime |
| WebSockets | coder/websocket; context cancellation, 16 KiB frames, exact Origin, authenticated first-frame device proof | A connected socket is not proof of current host/device authority |
| Internal transport | grpc-go with generated Protocol Buffers; Buf config and checked-in generated files | The bridge carries method/path, bounded JSON bytes and selected headers; it does not run protobuf JSON conversion on the public contract |
| Public contract mapping | JSON bytes preserve integer milliseconds, nullable fields and error bodies from document 10 | Internal transport changes can be made separately; a future typed RPC expansion must preserve the same public fields and semantics |
| Database driver | pgx v5 and pgxpool; parameterized SQL with explicit transactions | Query and constraint behavior remain visible during review; no ORM change tracking |
| SQL generation / migrations | sqlc query configuration and generated access; Goose versioned migrations | Handwritten SQL remains necessary for lock-sensitive workflows; generated artifacts must be reproducible |
| Isolation | PostgreSQL constraints, row/advisory locks and bounded SERIALIZABLE retries | Retries replay only transaction-local work; SMTP, Kafka and media I/O never occur inside a domain transaction |
| Identity | Verified email, opaque session cookies, HMAC identity lookup and AES-GCM private delivery payloads | Seeded operator sessions are labeled sandbox shortcuts; they do not prove email ownership |
| Redis | go-redis for expiring presence/routing and transient room fan-out | Loss cannot grant membership, renew authority or recreate quota; PostgreSQL snapshot recovery remains authoritative |
| Kafka | franz-go and a single-node KRaft broker; outbox publication after database commit | At-least-once delivery; consumers need durable deduplication and independent sink receipts |
| Analytics | clickhouse-go with event IDs, replacement/deduplication and explicit expiry filtering | Analytics outages queue work; they cannot stop a valid transactional commit or authorize playback |
| Notifications | Mailpit-only SMTP with stable logical delivery IDs and encrypted short-lived secrets | A crash after SMTP acceptance and before receipt commit may produce another email with the same Message-ID; no claim of SMTP exactly-once delivery |
| Media | FFmpeg-generated HLS; Shaka Player for VOD/live; same-origin gateway authorization on manifests and segments | Browser timers are cooperative gates. Previously buffered video cannot be revoked by a later server denial; no production DRM claim |
| Frontend | React/TypeScript, Vite and React Router | Node builds assets only; gateway serves the built application |
| HTTP state | TanStack Query for HTTP reads/mutations; WebSocket authority managed by the room hook | Cached quota display is never a permit. Playback freshness compares host epoch and authorityVersion independently of command sequence |
| UI | Tailwind with small shadcn-style/Radix primitives; Recharts for sandbox operational displays | Components present server results; no fabricated success or hidden domain policy in charts |
| Time | PostgreSQL authoritative time; sandbox forward-only domain offset; browser monotonic deadline conversion | Wall-clock changes and clock pong never extend authority. Time advance invalidates active playback authority |
| Diagnostics | slog JSON, OpenTelemetry trace context and Prometheus bounded route labels | No raw invite URLs, tokens, emails or chat bodies in request logs/event properties; account/party IDs are not metric labels |
| Tests | Go unit/integration/fuzz/race tests; Vitest, Playwright and k6 | Dependency tests need their real dependencies; skipped suites remain unverified, not passing evidence |

## Source module ownership

| Module | Responsibility | Must not own |
| --- | --- | --- |
| cmd/gateway, cmd/core, cmd/worker | Configuration, dependency construction, process startup/shutdown | Product rules or duplicated authorization |
| internal/config | Validated deployment settings and demo origin constraints | Domain eligibility or mutable user state |
| internal/gateway/http.go | Public HTTP validation, bounded ingress, selected-header forwarding and frontend assets | Membership, quota arithmetic or host renewal decisions |
| internal/gateway/websocket.go | Connection lifecycle, device proof forwarding, bounded event queues and snapshot recovery | Invented authority deadlines or trust in transport liveness |
| internal/gateway/media.go | Safe catalog paths, core authorization and rewriting local HLS references | Permission from a query parameter alone or arbitrary remote URL fetching |
| internal/transport | Generated gRPC boundary to the core's standard HTTP handler | Private core routes reachable through public HTTP |
| internal/core/auth.go | Challenges, verification and secure sessions | Party admission during email delivery |
| internal/core/party.go | Frozen roster, cooldown, lifecycle, invitation redemption and first-admission serialization | Timelines or quota accounting copied into handlers |
| internal/core/device.go | Account-per-party leases and explicit device generation transfer | A global single-device restriction |
| internal/core/playback.go | Host epochs, independent authority version, readiness reports and canonical commands | Quota attribution from the currently selected title |
| internal/core/quota.go / measurement modules | Account budget locks, immutable segments, bounded permits and shared interval ingestion | Separate Premium analytics that bypasses validated measurement |
| internal/core/social.go | Membership-scoped chat, dedupe, input/rate limits and reactions | Rendering markup, indefinite chat retention or arbitrary emoji |
| internal/core/operator.go | Explicit sandbox scenarios, failpoints, clock and synthetic entitlements | Production staff access or arbitrary SQL execution |
| internal/db, migrations, queries | Migration execution, SQL generation, constraints and private payload encryption | Public application endpoint routing |
| internal/worker publisher/consumer | Outbox transport and per-sink durable receipts | Granting admission, usedAt, playback or quota from an event |
| internal/worker notification/analytics/maintenance | External sink adapters, expiry and retention jobs | Making worker timeliness necessary for access expiry |
| apps/web/src/domain | Pure clock, ordering, drift, live mapping, gate and interval functions | Fetch, browser storage or server authority |
| apps/web/src/features | Auth, party, player, chat and operator presentation | Independent competing copies of canonical playback state |

Actual filenames may split a responsibility into smaller focused modules. They must not combine unrelated rules merely to reduce file count.

## How SOLID is applied

**Single responsibility:** routing, transport, persistence, domain transactions, external delivery, playback synchronization and rendering have separate modules. The process entrypoints assemble dependencies. Feature components delegate protocol and player lifecycle work to hooks/modules.

**Open/closed:** infrastructure extensions belong behind existing adapters and stable event/HTTP contracts. Adding an analytics sink must not edit room admission or quota authorization. Future customer-care restoration requires its own audited adjustment operation; it must not mutate historical evidence or reinterpret cleanup.

**Liskov substitution:** alternate transport/sink implementations must preserve cancellation, structured errors, deduplication, ordering, authorization and retry behavior. A fake that grants media or reports delivery success without the real side effect is not an acceptable replacement. Tests use real domain behavior and fake only external boundaries where needed.

**Interface segregation:** the gateway depends on the generated core RPC client, not a shared database repository. Notification and analytics adapters operate on their own bounded inputs. Avoid a universal service interface exposing every repository method to every consumer.

**Dependency inversion:** process entrypoints inject configured clients/handlers; domain transactions do not import gateway/player code. Narrow interfaces are appropriate at network and sink seams. Concrete helpers are preferred inside a cohesive transaction rather than adding a repository interface for each SQL statement.

SOLID is a review criterion, not a reason to add speculative factories, plugin systems, inheritance hierarchies or wrappers around every dependency. PostgreSQL remains the authority even when adapters are replaced.

## Correctness decisions that frameworks do not supply

- Persist changes and sanitized outbox events atomically; return usable private share links independently of email processing.
- Validate host media readiness before renewing authority. READY alone never resumes a paused timeline. A stale pre-seek report cannot replace a newer anchor.
- Refresh authorityVersion even if playback sequence is unchanged. Guests accept freshness independently and stop by the last valid deadline.
- Use one canonical open measurement segment per party/account. Title, device and billing changes cut over at a server timestamp; late reports retain their original immutable identity.
- Serialize account reservations; concurrent parties consume additive elapsed viewing time. Both report adapters dedupe by session and ordinal.
- Treat uncertain lost reports separately from confirmed viewing and reserved budget. Never infer confirmed watch time from bytes fetched, admission or a lagging dashboard.
- Enforce expiry on every request/media gate. Retention workers remove data; worker downtime must not expose expired chat.

## Verification and limitations

The decisions above describe the intended implementation boundaries. Compilation, tests and browser evidence must independently establish which paths work. See [verification status](22-handoff-status-and-verification.md) and the plan ledger for actual results. Container image digest checks do not prove that Compose starts successfully. Local browser playback does not prove production licensing, anti-tamper enforcement, failover or billion-connection capacity.

## Framework behavior verified during implementation

- Shaka probes the first VOD segment and a live playlist midpoint for codec/timestamp discovery before playback. Gateway derives these bounded metadata probes from its own generated playlist; core permits them only for the current Premium host/device/session. Paused seeks load around the canonical target. These loads create no viewing interval. Guests still need current playback permission.
- HLS program dates accept both RFC3339 timezone offsets and FFmpeg's ISO8601 `+0530` form, then normalize timestamps. Browser permit starts round up submillisecond server timestamps; permit ends round down. This avoids both premature starts and loss of valid measured intervals.
- A scenario generation is distinct from the clock-advance run ID. Reset rotates the generation. Kafka consumers discard obsolete generations before timestamp validation and repeat the check under the reset fence before effects. ClickHouse queries filter the generation and domain clock; explicit pruning is scoped to its captured generation. A collection-time TTL supplies a real-time privacy cap.
- Notification delivery is Mailpit-only. Ordinary valid email addresses are accepted without an invented `example.test` restriction. Permanent malformed delivery/SMTP errors are isolated with bounded safe categories; transient errors retain encrypted payload for retry. Reissue checks the current invitation version.
- Request/trace IDs survive the SQL outbox and Kafka envelope. Request logs omit raw URLs and diagnostic metrics use bounded route labels. Kafka retention is29 days with1-hour segments to leave deletion margin below the30-day identifiable queue cap.
- Docker Desktop per-user installation may require its `resources/bin` directory on the current shell's PATH for the credential helper. This is an environment setup issue, not a change to application architecture.

Docker runtime validation required an explicit Kafka volume ownership initializer, IPv4 ClickHouse health probing, and a separate bridge ingress network for loopback-published endpoints. Authority stores remain on the internal private network. Only gateway and the explicitly selected local dashboards join ingress. These setup changes preserve the one-instance Go service topology.


## Analytics dashboard and service corner-case UI — 2026-12-08

The operator page now composes two focused React modules: `ProductAnalytics` renders aggregates and `ServiceScenarios` coordinates existing, allowlisted demo endpoints. No new UI framework or dependency is introduced. TanStack Query polls analytics every five seconds, cancels unused reads, disables automatic retries, and keys results by the sandbox run. The operator credential stays in page memory; no localStorage credential is added. Loading, empty, delivery backlog, service failure and recovery states are explicit. Recharts presents Premium/sponsored viewing separately from quota debit, plus UTC-day totals and a readable content table.

Only the public gateway exposes `GET /api/v1/demo/operator/analytics`. Core applies the same demo-mode, operator-key, loopback and Origin checks as other operator routes and performs a bounded, timed, redirect-disabled request to the worker's private `GET /analytics`. Worker authenticates again. These are read paths; ClickHouse never becomes a playback/authorization dependency. Product facts come from ClickHouse, while PostgreSQL supplies pipeline backlog/receipts. No raw account, party, email or purchase identity leaves the aggregation boundary.

The worker separates HTTP/query orchestration (`analytics_query.go`) from pure interval aggregation (`analytics_report.go`). ClickHouse `FINAL` removes event replays; canonical session/ordinal selection applies the highest correction version before aggregation. All queries filter the captured scenario generation, domain expiry and occurrence time. A shared reset fence prevents mixing generations. A sweep counts distinct active accounts per room/title, including overlapping intervals from the same account only once for group overlap. UTC-day splits conserve exact confirmed milliseconds and debit through midnight. Group-overlap sweeps retain nanosecond timestamp precision until the final millisecond aggregate, so endpoint rounding cannot inflate a confirmed period.

This remains an explicit local sandbox query: at most 100,000 canonical intervals, two million scanned rows, 128 MiB query memory, five seconds per ClickHouse query and eight seconds per worker request. A concurrent-read guard protects the single worker. Exceeding limits fails visibly instead of truncating totals. A production historical dashboard should move exact overlap into bounded/materialized analytical queries before raising these limits. No capacity claim follows from this feature.

Purchase completion now emits the documented `premium.purchase.succeeded` event with a real purchase ID and `simulated=true` in the purchase SQL transaction. Existing idempotency prevents double emission. Legacy event fields are read when present; previously stripped legacy properties cannot be reconstructed. The dashboard reports sandbox counts and purchasing accounts, with no invented funnel denominator, title conversion attribution or causal effect. Unproduced playback-start events are omitted rather than displayed as zero sessions.

Scenario cards use actual existing fault mechanisms. Faults have a visible active state and an explicit restore button; their API acknowledgement is never presented as a passed correctness test. Boundary fixtures require reset consent for each run, report partial failures honestly, refresh server state and require sign-in afterward. The expiry recipe prepares the boundary, advances domain time and invokes the real bounded expiry worker. A prepared capacity fixture does not launch players or prove throughput. The UI never executes Docker/shell commands.

These boundaries follow SOLID through single-purpose modules and existing network seams. No repository wrapper, generic scenario engine, alternative analytics store, or new service instance was needed.


## Premium identity and account-cache correction

PremiumAccess is a focused React module for exact-email sandbox entitlement changes; synthetic alias/session/quota controls remain separate. The target defaults to the authenticated account email, can be changed explicitly, and is echoed after success. Core resolves a normalized verified-email key to its existing account ID, then reuses the same quota lock, segment cutover, entitlement version and atomic sanitized outbox transaction. An email does not get converted into a fixture alias, no new identity is created, and supplying both target forms is rejected.

The existing app normalizes sign-in email addresses to lowercase and derives initial display names from that local part. It preserves punctuation, so hosta@example.test and host.a@example.test remain separate accounts. This is an application identity policy, not a claim about all email providers.

TanStack Query account data is invalidated after the local operator mutation. AuthProvider also refetches the account on every window focus, avoiding the global ten-second stale-time exemption when an operator window changes another tab's entitlement. Frontend eligibility is presentation only: core still authorizes creation and enforces cooldown transactionally. The regression suite verifies the real button transition and usable invitations, plus exact-email identity, unverified/missing targets, ambiguous input and downgrade behavior against PostgreSQL.

## Current architecture and playback continuity — 2026-12-08

See [HLD decision IDs C1-C12](24-high-level-design-and-justification.md) and the [data-flow/retry diagrams](30-data-flow-and-recovery.md) for the current deployment. These diagrams keep the three Go process boundaries and nine long-lived default containers explicit; logical modules are not extra services.

Shaka player lifetime is independent of short allowance renewal. The local live-catchup scheduler bounds retries; a guest reloads its manifest/media inside the same player and seeks to accepted host program time. Guest recovery cannot call host.media/playback.command or establish the shared live generation. If the shared target itself is unavailable, the host remains responsible for changing shared time; guest permission gates still apply.

Same-device host refresh fences the prior host connection and closes only the host's old measurement session, preserving guest continuity. Explicit transfer remains a separate epoch-changing operation. At VOD completion, browser position is bounded by catalog duration so encoder padding cannot cause rejected host reports and eventual lease expiry. Room lifetime and media duration stay separate; host renewal, chat and title switching remain available after content ends.

These choices use focused domain/player helpers and existing protocol boundaries. They introduce no extra authority service, new framework, guest-to-host recovery command or global cache of invented playback state.
