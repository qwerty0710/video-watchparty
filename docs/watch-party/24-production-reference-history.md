> Historical production reference, archived 2026-12-08. This preserves the prior document, including superseded local-stack statements. Use [the current HLD](24-high-level-design-and-justification.md) and [current data flows](30-data-flow-and-recovery.md) for implementation decisions. Shards, replicas, CDN and scale targets here are not deployed.

# Watch Party high-level design and component justification

**Status:** logical design retained; the approved local implementation uses three Go processes, Kafka and ClickHouse. See documents 26 and 28 for active framework decisions and document 22 for verification. This document explains responsibilities, data flow, consistency, technology choices, alternatives, and limitations. It does not replace the detailed [contracts](10-http-websocket-and-error-contracts.md), [quota algorithm](12-rolling-quota-and-concurrency.md), or [implementation plan](18-implementation-plan.md).

**Editable diagram:** [Excalidraw source](diagrams/watch-party-production-reference.excalidraw) · [PNG preview](diagrams/watch-party-production-reference.png). Open Excalidraw and drag the `.excalidraw` file onto its canvas, or use Open. Boxes, text, groups, and connectors are native editable elements. The PNG is a rendered preview, not an embedded screenshot inside the editable scene.

Concrete framework/library selections, ownership and version policy are in [the selected stack](26-technology-stack-and-frameworks.md). This HLD's production reference options remain separate from the local implementation dependencies.

## 1. Product and design objectives

A Premium creator invites up to 99 verified email identities into a private room. Everyone follows the creator's selected VOD/live content and playback position. Rooms expire 24 hours after creation. One account can use only one device in each room, but can watch different rooms simultaneously. Non-Premium playback across those rooms consumes one additive 24-hour allowance in a rolling 30-day window. Chat and reactions support group viewing; metrics measure acquisition, content interest, viewing quality, and eventual Premium conversion.

The design must preserve privacy, one host authority, creator eligibility, and quota correctness during failures. It must also protect existing sessions during popular-release traffic spikes. Strong consistency applies to these invariants, while asynchronous delivery is acceptable for notifications, analytics, reactions, and recoverable presence.

The production target remains 10M rooms and up to 1B participant connections. The local Go/React/Docker demo demonstrates semantics and measures its actual capacity; it cannot certify that production target.

## 2. Logical architecture

```mermaid
flowchart TB
  C[Host and guest clients]
  E[Edge ingress and load balancing]
  I[Identity and entitlement adapter]
  P[Party and invitation authority]
  A[Account quota and creator eligibility authority]
  W[Real-time connection gateways]
  T[Party timeline and device authority]
  U[Universal playback measurement]
  S[Chat and reactions]
  D[(Authoritative transactional shards)]
  R[(Redis transient routing and fan-out)]
  O[Transactional outbox and workers]
  N[Private email delivery]
  X[Analytics and observability]
  M[Media authorization and DRM integration]
  V[CDN media delivery]

  C <-->|HTTPS and WSS| E
  E --> I
  E --> P
  E --> A
  E --> U
  E <-->|WebSocket routing| W
  W <--> T
  W <--> S
  W <--> R
  T --> D
  P --> D
  A --> D
  U --> D
  U -->|Sponsored intervals only| A
  S --> D
  I -->|Verified identity and subscription version| P
  I --> A
  P -->|Authorized participant and room bounds| M
  A -->|Reserved playback allowance| M
  T -->|Current host and device epoch| M
  C -->|Playback authorization| M
  M -->|Bounded media session| C
  C <-->|Video segments| V
  D --> O
  O --> N
  O --> X
```

Arrows show logical dependencies rather than a requirement for one network hop per box. Local implementation combines the authorities in one transactional Go core and database, with separate single-instance Go gateway and worker. Production partitions their ownership and uses direct, versioned internal interfaces. Critical writes use database transactions; workers do not tail arbitrary tables without an outbox contract.

The CDN is a separate media path: the party backend does not relay video. The host's device chooses controls, while the server validates and persists the canonical timeline. Clients never use another guest as a source of authority.

## 3. Component responsibilities and reasons

| Component | Responsibility | Why it is used | Tradeoff / alternative |
|---|---|---|---|
| Browser application and media player | Authentication journey, room UI, video, readiness, local drift correction, chat/banner | A local browser app makes host/guest flows easy to demonstrate and test in isolated contexts | Browser timers and sample URLs do not provide production DRM enforcement; UI is not authorization |
| Edge ingress / load balancer | TLS termination, route HTTP/socket connections, request-size bounds, rate limits, regional routing | Distributes release spikes and prevents one backend instance being the entry bottleneck | Existing live sockets cannot be instantly moved by a load balancer; reconnect and draining still needed |
| Identity/entitlement adapter | Verify email/account, report Premium status/version, consume eventual real purchase updates | Invitation identity and host sponsorship require a trusted account source | Reuse platform identity, not a second account system; cache only within declared validity |
| Party/invitation authority | Room lifecycle, fixed roster, claims, usedAt, expiry, admission | Privacy and cancellation/admission races need one transactional decision point | Must fail closed if membership/expiry cannot be established; content metadata may be cached but not used to bypass authorization |
| Account authority | Seven-day creator guard and account-wide rolling playback budget | The same account can participate across independent rooms; room-local counters would double spend | Account-routed ownership adds a network dependency; unrelated accounts remain independently available |
| Timeline/device authority | One host device, participant device leases, fencing, canonical content/timeline | Prevents split-brain host control and stale-device takeover while preserving ordered playback | Short authority leases increase renewal load and false pauses under poor networks |
| Universal playback measurement | Server-bound sessions and validated viewing intervals for every host/guest; immutable title/class segments | Premium viewing must appear in popularity and actual group overlap even though it bypasses sponsored quota | Common dedupe across report adapters; only sponsored intervals invoke quota debit, not all viewing |
| Real-time gateways | Maintain sockets, deliver accepted controls/chat and party.authority freshness snapshots, track transient presence | Guests need renewed authority even without new commands, including Premium guests without quota permits | Coalesce by authorityVersion, not playback sequence; never extend a deadline from a transport ping |
| Redis transient bus | Route party subscriptions, distribute ephemeral events, short-lived presence/rate counters | Fast fan-out across gateway instances without polling the authority database | Pub/Sub can lose messages; recover from authoritative snapshots/history. Redis is not durable quota or host ownership |
| Chat/reaction module | Persist accepted chat, dedupe retries, validate messages, coalesce reactions | Chat is mandatory; messages need reconnect history while reaction animations can be best effort | Separate social backpressure from controls so reaction floods cannot starve playback |
| Authoritative transactional database | Persist roster, guards, leases, timeline, reservations, intervals, message IDs | Transactions, uniqueness, and row/version checks make correctness enforceable under races | One database instance cannot meet the global target; production requires partitioning, replication, and fenced failover |
| Transactional outbox | Commit domain event intent with successful state mutation | Prevents a successful join/purchase/usage change from disappearing when event publication fails | At-least-once delivery requires consumer dedupe; backlog must be bounded and monitored |
| Private notification worker | Send invitation/verification emails from encrypted short-lived payloads | Notification providers are slower and burst-limited; email cannot block room creation | Hash-only invite tokens cannot be reconstructed for delivery; encrypted delivery payload is separate from analytics |
| Analytics pipeline / query store | Aggregate funnel, title interest, watch hours, conversion association | Product questions require history and aggregates without expensive queries on live authority tables | Eventual results and retention limits must be visible; attribution is not causal proof |
| Operational telemetry | Metrics, traces, structured logs, alerts, SLOs | Explains pauses/failures and establishes whether engagement metrics reflect real viewing | Control sampling and label cardinality; never label metrics by account or party |
| Expiry/retention workers | Delete chat, expire feature records, reconcile safe reservations, retry cleanup | Lifecycle and 30-day retention require reliable background erasure | Workers cannot decide access lifetime alone; request/player gates enforce expiration even while cleanup is down |
| Media authorization / DRM integration | Bind content access to party, current device, host authority, entitlement and budget | Authorized UI alone cannot prevent a modified client from continuing to fetch protected content | Production dependency; sample demo has cooperative stopping and no commercial DRM guarantees |
| CDN/origin | Deliver VOD/live manifests and video segments | Video bandwidth is much greater than control traffic; existing streaming infrastructure provides cache/ABR delivery | CDN capacity and origin/DRM spikes require separate testing; per-user tokens should not destroy shared segment cacheability |

Do not add a standalone service deployment for every row in the demo. Separate modules and explicit ownership make later extraction possible without imposing a distributed system on a laptop.

## 4. Technology choices and justification

| Choice | Local use and reason | Production interpretation / limits |
|---|---|---|
| Go / TypeScript | Go owns backend processes; TypeScript owns React browser logic | Generated internal protobuf and public JSON contract tests prevent cross-language mismatch; server validation remains mandatory |
| React + Vite | Clear player/chat/operator state, fast local startup, easy browser testing | Playback correctness belongs in tested timeline/gate modules, not incidental component rerenders |
| chi / coder-websocket / grpc-go | Standard Go HTTP routing, context-aware WebSockets and internal Protocol Buffers RPC | Benchmark real gateway connection memory, authority latency and database contention before production sizing |
| PostgreSQL | ACID transactions, conditional writes, constraints, interval queries; explicit `pgx` SQL shows lock semantics | Shard party/account workloads. Managed synchronous replication/fenced failover required for declared durability; plain async promotion is unsafe |
| Redis | Low-latency ephemeral fan-out and rate/presence TTLs | Loss tolerable through snapshots; never use an unfenced distributed cache lock as the sole guarantee for quota or host ownership |
| WebSocket over TLS | Bidirectional host controls, acknowledgements, chat, lease signals | Prefer over repeated polling. SSE + HTTP is feasible, but maintaining one bidirectional protocol is simpler here |
| HLS / Shaka Player | Browser VOD/live demonstration with program timestamps and DVR | Reuses segmented streaming; does not itself synchronize clients or enforce account quota |
| FFmpeg | Generate synthetic clips and a deterministic live feed | Fixture tool only, not a proposal to rebuild the platform's transcoding pipeline |
| Mailpit | Exercise real local email verification/invitation without external accounts or costs | Replace adapter with existing email service; keep retries/identity binding |
| Docker Compose | Reproduce three Go processes, PostgreSQL/Redis/Kafka/ClickHouse/Mailpit and isolated test resources | Local orchestration only; no Kubernetes requirement for the demo |
| Go fuzz/race + Vitest | Domain math, edge boundaries, randomized lifecycle/quota sequences | Property tests expose classes of races but do not prove distributed infrastructure availability |
| Playwright | Multiple isolated identities and actual decoded-video behavior | Socket-only tests cannot prove synchronization; browser tests still have a supported runtime/network envelope |
| k6 | Parameterized creation/join/socket/reconnect load | Distributed generators and real dependencies required for production throughput evidence |

Infrastructure context (the approved local stack includes Kafka and ClickHouse; other production options remain alternatives):

- **Kafka or an equivalent durable partitioned event log:** justified when independent notification/analytics consumers need replay and burst buffering at high throughput. Partition critical aggregates by stable owner key, batch usage summaries, dedupe consumers, and do not publish raw invitation secrets. The approved local deployment includes Kafka; the PostgreSQL outbox still closes the transaction/publication gap.
- **ClickHouse or an equivalent columnar analytics store:** justified by large append-heavy event volumes and title/cohort aggregate queries. Keep it outside entitlement/lease decisions; enforce source and derived retention. PostgreSQL aggregate queries suffice locally.
- **OpenTelemetry, Prometheus, Grafana and a trace backend:** reference production instrumentation/monitoring stack. OTEL correlates requests; Prometheus handles bounded metrics; Grafana visualizes; trace storage supports sampled diagnosis. Local dashboard/structured events remain the selected demo implementation.

No Kafka, ClickHouse, Kubernetes, global database vendor, or managed-cloud account is required to implement the approved local plan. Production vendor selection and sizing require benchmarking and budget.

## 5. Data ownership and consistency boundaries

| Owner key | State | Consistency | Why |
|---|---|---|---|
| `accountId` | Creator eligibility, entitlement version, rolling intervals/reservations | Serialized/linearizable account mutations | Parallel rooms must not spend the same budget or bypass creation guard |
| `partyId` | Roster, invitations, usedAt, expiration, host/device leases, timeline | Ordered strongly consistent party mutations | Admission/cancel and host transfer must have an unambiguous winner |
| `(partyId, accountId)` | Guest current device + connection generation | Atomic compare-and-set under party authority | One device per room without banning the account from other rooms |
| `playbackSessionId` | Immutable title/revision/billing class, recorded authorization bounds, deduped intervals | Durable validation and non-overlapping cutovers; sponsored debit serialized by account | Late A reports remain A after switching to B; Premium viewing measured without consuming quota |
| `partyId` | Chat accepted IDs/history | Durable acceptance + eventual recipient delivery | Retry dedupe and reconnect history, no global message order needed |
| Gateway/room subscription | Presence/reaction delivery | Eventual/best effort | Temporary loss cannot grant content or spend quota |
| Event ID / time partition | Business/operational telemetry | At-least-once ingest, idempotent effects | Durability and recovery without blocking normal playback on downstream analytics |

Local creation and cancellation use one PostgreSQL transaction. Production account and party shards need an explicit reserve/create/confirm workflow and recovery log. A timed-out account reservation must not be released while room creation might have committed. Cancellation must durably make the unused room inadmissible before releasing its creator guard; otherwise a first-join race can bypass the seven-day restriction.

Global consistency here means consistent account ownership regardless of the caller's region. It does not require every timeline command to perform a worldwide consensus round. Requests route to the authoritative account/party owner; ownership migration is fenced.

Measurement session opening is serialized read-or-create with one open segment per party/account, not an unconstrained insert. Different request keys return the same matching segment; partial database uniqueness and atomic non-overlapping cutovers prevent double-counting one player's time through multiple session IDs. Another party remains independent and additive (TC-OBS-006).

## 6. Main flows and reasons for their ordering

### Create and invite

1. Verify Premium creator and validate 1–99 distinct invited identities.
2. Under creator guard/party transaction, enforce cooldown and create room/roster with original expiration.
3. Commit sanitized outbox event and private notification delivery references.
4. Return creation result; deliver emails asynchronously with bounded retries.

**Reason:** strong authorization/capacity before exposure; notification latency must not hold database locks. Duplicate requests return one logical party.

### Authenticate, admit, and join late

1. Verify invited email; redeem token and bind account.
2. Admit under room lock, verify expiry/roster, mark first guest use, acquire per-party device lease.
3. Load latest canonical snapshot/media; estimate clock offset.
4. Every viewer opens an immutable playback measurement session. Non-Premium guest additionally obtains a reserved permit. At readiness, recalculate target and start if all gates pass.

**Reason:** private identity verification precedes room disclosure; admission is independent of playback eligibility; seeking at readiness prevents late joins from using stale positions.

### Control and synchronize

1. Host sends command with current epoch/revision and idempotent request ID.
2. Party authority validates and commits sequence/anchor/server time.
3. Gateways distribute accepted state; clients extrapolate position locally and correct drift.

**Reason:** event-driven anchors avoid per-frame/per-second central position broadcasts. Snapshots repair gaps without replaying the whole party history.

Host renewal is a separate versioned path: about every 1.5s it carries complete latest readiness and requested playback intent. The server commits any required PAUSED transition before lease extension, advances authorityVersion and publishes a full party.authority snapshot to all viewers. Playback sequence need not change for a deadline refresh. Guest acceptance uses host epoch + authorityVersion; older snapshots cannot regress state or shorten deadlines. Lost immediate buffering PAUSE is repaired by the repeated renewal report, while loss of all renewal traffic reaches the previous five-second cutoff. READY alone never resumes; current-host explicit PLAY is required.

### Transfer host

1. Creator explicitly requests takeover using expected current epoch.
2. Authority atomically increments epoch, fences old device and pauses timeline.
3. New device obtains snapshot and resumes explicitly; guests reject old-epoch commands.

**Reason:** connection loss is ambiguous; epochs and deadlines prevent two apparently connected devices from independently controlling playback.

### Spend shared allowance

1. Route each sponsored session's request to the account quota owner.
2. Atomically compute rolling usage plus outstanding reservations and grant a disjoint bounded slice.
3. Player/media authorization respects the slice, host/device authority, and room expiry.
4. Settle validated intervals idempotently; reclaim unused allocation only when it cannot still be consumed.

**Reason:** a read-then-decrement or independent room deadline allows concurrent double spending. Pushed exhaustion notifications are helpful UI, not the invariant enforcement mechanism.

### Measure and erase

1. Common measurement validates intervals for Premium and sponsored viewers, preserving immutable title/class and deduping by session/ordinal. Sponsored intervals additionally debit quota; Premium intervals have zero quota charge.
2. Domain commit includes durable event intent; worker publishes asynchronously.
3. Consumers dedupe and derive content/funnel metrics from all confirmed intervals, not quota debits alone.
4. Expiry gates stop access immediately; workers delete chat and expired identifiable feature records with retry/lag alerts.

**Reason:** reliable metrics should not disappear on publication failure, and delayed deletion must never extend room access.

## 7. VOD, live, and the guest playback gate

VOD target while playing is `anchorPosition + (serverNow - anchoredAt) × rate`; paused target is the anchor. Clamp to duration and authority cutoff. Guest buffering does not pause other guests; host buffering pauses shared state. Late readiness/autoplay failure is explicit and excluded from playing-client drift samples while still measured as startup failure/delay.

The host can seek VOD forward/backward while paused or playing. A seek advances canonical sequence and guest target but keeps the same title/revision/measurement segment; elapsed viewing alone consumes quota, so skipped distance is not charged and rewatching consumes new actual seconds. HostMediaReport.observedSequence fences delayed pre-seek position reports. If seeking stalls media, normal readiness pause and explicit host resume apply. Live seeking remains within the available DVR window.

For live streams, map playback to shared HLS program timestamps. Guests follow the host's delayed point, not their own live edge. A target outside the common DVR range requires a paused/resync state. Segment sequence numbers alone are not shared wall-clock time.

The guest may play only with current membership, room lifetime, device/connection generation, host authority/entitlement, playing timeline, media readiness and quota or Premium authorization. Deadline handling remains local even if a push notification is lost. Commercial enforcement also requires bounded signed media access and DRM/license integration; sample HLS alone cannot prevent copying or buffered continuation by a modified client.

## 8. Rolling allowance correctness

```text
window = (now - 30 days, now]
consumed = sum(overlap of SPONSORED ledger intervals with window)
available = max(0, 24 hours - enforced sponsored consumed - unsettled sponsored reservations)
```

Two concurrent 60-minute sessions consume 120 minutes. With 10 minutes remaining and two equally active sessions, they can watch about five minutes each; allocation fairness is best effort. Switching parties/devices never resets account history. Old intervals leaving the window restore allowance continuously.

Premium intervals remain in the universal viewing ledger but are excluded from the quota sum, including after downgrade. Enforced sponsored consumed includes confirmed debit and explicitly identified conservative uncertain debit; confirmed watch-time analytics excludes uncertainty. Do not aggregate all viewer classes merely because they share the same interval table.

The local design uses at most five-second permits and a one-second cooperative stop tolerance. Preserve confirmed, reserved, and uncertain amounts separately. An unknown crashed-client outcome must not be instantly refunded or falsely reported as confirmed watch time.

Reservations store immutable playbackSessionId/contentId/contentRevision, not merely the party's current title. At a switch from A to B, close A's segment at server cutover and open B's. Late pre-cutover A reports keep A's identity; post-cutover A intervals are rejected. Upgrade similarly splits sponsored and Premium segments. Universal interval reporting and compatibility permit settlement share canonical dedupe, so retries cannot inflate watch hours or charge twice.

At 990M sponsored guest sessions, five-second renewals imply approximately 198M reserve calls/s, before settlement and other work. This is a major unsolved capacity validation/tuning obligation, not proof that more PostgreSQL replicas make it cheap. Production optimizations may batch account-owner processing and use larger disjoint reservations with separate host/device enforcement. Longer grants must not weaken quota correctness or the short host-authority cutoff; such optimization is a reviewed future implementation change, not a silent replacement of local permit contracts.

## 9. Availability, recovery, and tradeoffs

| Failure | Behavior | Reason |
|---|---|---|
| Host silent/disconnected | Pause by five-second authority deadline; creator may explicitly take over | Bounded failure detection preserves one source of control |
| Party database quorum unavailable | No new membership/transfer/control decisions; existing authority expires | Privacy and host fencing outrank speculative availability |
| Quota owner unavailable | No new sponsored grants; valid reserved slices finish then pause | Cannot spend a balance independently in multiple partitions |
| Redis/fan-out unavailable | Mark degraded, bounded deadlines apply; restore via snapshot/history | Ephemeral bus cannot be a correctness dependency with fail-open fallback |
| Analytics worker unavailable | Outbox backlog; normal playback continues until explicit capacity protection threshold | Decouple measurement from critical player path |
| Cleanup unavailable | Expired access already denied; retry deletion and alert lag | TTL workers are not authorization clocks |
| Regional failure | Re-establish fenced authority/quorum before resume; do not promote stale spending state | Async replicas cannot guarantee zero acknowledged-data loss |

Target core availability 99.99% monthly and social 99.9%. Partition behavior still intentionally denies unsafe new operations. Availability percentages are measured user-operation SLIs, including dependency-caused failures, not a promise to remain writable during every network split.

Production requires multi-AZ replicated authority and cell isolation. Zero regional RPO requires synchronous guarantees and has latency/availability cost; otherwise publish nonzero RPO. Reconnection uses exponential backoff with jitter and current snapshots. Rollouts drain sockets and maintain compatible contracts.

## 10. Scaling around a popular release

| Workload | Planning magnitude | Response |
|---|---|---|
| Party creation | 10M/60s ≈166,667/s; ~333,334/s stress | Pre-scale ingress/authority cells, batched roster writes, idempotency and admission control |
| Invitation identities | Up to 990M | Durable batched roster, independently throttled async email delivery |
| Connections | Up to 1B | Dedicated regional gateway fleets, bounded buffers, sharded subscriptions, reconnect jitter |
| Quota | Nominal ~198M five-second renewals/s; early renewal/clipping can be higher | Account sharding/serialized owners; benchmark batching and reservation tradeoffs |
| Guest authority freshness | ~660M deliveries/s at 10M full rooms and 1.5s host renewal | Coalesce latest versions and benchmark gateway proof distribution; no invented deadline extensions |
| Universal measurement | Nominal ~200M five-second interval reports/s for 1B viewers | Include Premium sessions; batch exact intervals, do not double-count sponsored settlement as a separate measurement producer |
| Popular title | Many parties selecting one title | Hash party/account keys; salt analytics keys; pre-warm media/DRM/auth dependencies |
| Media | 1B at 2Mbps ≈2Pbps | Existing CDN/origin capacity planning, not backend fan-out |

Protect existing playback ahead of new creation. Coalesce/drop reaction animations, reduce optional telemetry, rate-limit social traffic, then throttle new work with retry hints. Isolate control queues from chat/reaction queues. Do not bypass membership, host epochs, or quota during overload.

Pre-scaling alone does not establish feasibility. Invitation email providers, identity, subscription checks, DRM, origin, storage, and event processing need independent capacity tests and budgets. The [capacity analysis](15-capacity-cost-and-failure-analysis.md) contains assumptions and load profiles.

## 11. Observability and business measurement

Operational views: create/join latency and errors, readiness, drift, host loss/takeover, stale command rejection, quota reservations/uncertainty, reconnects, outbox lag, cleanup age. Correlate through controlled traces/logs; no account/party IDs in metric labels.

Playback measurement is independent of entitlement charging: a Premium host and a sponsored guest each watching 60s produce 120 viewer-seconds and 60s of two-person overlap, while only 60s debits quota. An all-Premium pair produces the same viewing metrics and zero sponsored debit. Preserve original title/class on delayed and corrected intervals; never attribute historical viewing using the room's current title.

Business views: invite → verification → admission → playback → meaningful viewing → banner interaction → Premium purchase. Count title popularity by unique parties/viewers and confirmed hours, normalize by exposure, and separate sandbox events. Report 1/7/30-day associated conversions without treating last-touch attribution as causal evidence. Future controlled cohorts measure incremental conversion.

Delete identifiable feature events within 30 days and chat at room expiration. Keep longer-lived aggregates only when irreversible and sufficiently non-identifying. Retention applies to caches/derived stores/backups as documented; do not promise physical erasure from an unmanaged backup.

## 12. Local demo versus production design

| Concern | Local implementation | Production obligation |
|---|---|---|
| Deployment | React + one Go gateway + one Go transactional core + one Go worker, with Docker dependencies | No replicas or automatic failover in this topology; production cell design remains a separate target |
| Authority | One PostgreSQL instance for real transaction/race behavior | Shards, synchronous durability, safe ownership and failover |
| Fan-out | Redis Pub/Sub and local sockets | Regional gateway fan-out with bounded queues/routing |
| Identity/email | Synthetic verified accounts and Mailpit | Existing platform identity/provider trust and deliverability |
| Media | Generated VOD/live HLS | CDN, geo/rights policy, DRM/media-session enforcement |
| Analytics | PostgreSQL aggregates and operator dashboard | Durable stream/columnar analytics as benchmarked |
| Failure demo | Explicit operator controls and real selected container outages | AZ/region/large-fleet recovery drills |
| Evidence | Real unit/integration/browser/local-load results | Provisioned scale/SLO/media-enforcement proof |

This separation makes the system explainable in an interview and implementable by the next agent while retaining an honest production risk register.

## 13. Alternatives considered

- **Peer-to-peer/WebRTC media distribution:** rejected for this scope; existing CDN VOD/live playback, private access, NAT behavior and 100-person rooms do not need participants relaying licensed media. WebRTC becomes relevant if real-time voice/video is later required.
- **Host broadcasting video or positions continuously:** rejected; media bandwidth and host reliability become bottlenecks. Commands plus server anchors and CDN media are more efficient.
- **One global transactional writer:** rejected; unrelated rooms/accounts contend and regional latency affects every control. Use strong consistency per owning aggregate.
- **Eventual quota counters:** rejected; concurrent sessions can overspend. Atomic reservations are necessary.
- **Redis-only host/quota state:** rejected; cache loss, eviction, and unfenced failover can revive obsolete authority or lose budget history.
- **One active party per account:** rejected by explicit user requirement. Per-party devices plus shared account quota are preserved.
- **Kafka as synchronous room authority:** rejected; ordering an event stream does not by itself provide atomic invite/cooldown/quota transactions. Use it downstream if needed.
- **Full microservices/Kubernetes demo:** rejected; operational complexity adds little interview evidence. Logical boundaries and local containers are enough.

## 14. Verification and interview explanation

Trace design claims to existing tests: private invitation TC-ID-003/TC-PAR-008; cancellation race TC-PAR-007; host transfer TC-HOST-003; independent rooms TC-DEV-004; quota concurrency TC-Q-003/006; live mapping TC-LIVE-001/002; worker replay TC-OBS-001; retention TC-RET-001/002. Production-scale proof remains TC-LOAD-* and TC-RECOVERY-001 on appropriately provisioned infrastructure.

Review-fix regressions: TC-HOST-005/006 (healthy renewal and lost buffering PAUSE), TC-PLAY-007/008 (authority ordering and host seek), TC-Q-010 (shared report-adapter dedupe), TC-OBS-002–005 (Premium/mixed metrics and immutable late attribution). See [review corrections](25-design-review-corrections.md) for root causes, selected contracts and acceptance examples. These are design/test specifications, not implemented application test results.

An interview explanation can follow: product rules → separate media/control/data paths → account versus party consistency → join/control/takeover/quota flows → failure behavior → release-spike math → demonstrated evidence and production limitations. Use [the demo script](21-interviewer-demo-script.md) for the exact sequence.
