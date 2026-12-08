# Go implementation work order

The owner approved the Go implementation after the earlier TypeScript work order. The active architecture is three services, one instance of each, on Docker Compose. The original acceptance requirements below remain mandatory; its Node backend paths and commands are a historical planning record, superseded by this crosswalk and the [current runbook](19-local-setup-and-runbook.md).

| Responsibility | Active implementation |
|---|---|
| Public HTTP, WebSocket, protected media and SPA | `cmd/gateway`, `internal/gateway`; chi, coder/websocket |
| Identity, room/device/host authority, universal measurement and shared quota | `cmd/core`, `internal/core`; internal protobuf/gRPC |
| Schema and explicit SQL | `internal/db`, `migrations`, sqlc, pgx, Goose |
| Durable publication/delivery, analytics and deletion | `cmd/worker`, `internal/worker`; franz-go, SMTP, clickhouse-go |
| Browser | `apps/web`; React/TypeScript, Shaka, Vite |
| Local runtime/media | root `compose.yaml`, `Dockerfile`, `infra/media/generate.sh` |
| Verification/faults | `scripts/check.ps1`, `scripts/fault.ps1`, Go tests, Playwright, `tests/load` |

## Execution and acceptance

1. Preserve the original documentation, contracts and user changes. Resolve concrete Go/library/module choices in [document28](28-framework-decisions-and-module-design.md).
2. Create real schema constraints and transaction tests before authority code. PostgreSQL owns roster, device/host epochs and account-wide rolling quota. Redis is transient only.
3. Implement email verification/invitations with encrypted short-lived notification payloads. Persist the full authorization roster in the domain transaction; delivery cannot admit a guest.
4. Implement 24h expiry, the100-person cap, conditional unused-room cleanup, and the seven-day creation guard. Test races and boundary timestamps.
5. Implement fenced host/device transfer, full authority snapshots, readiness-induced pauses, seek and late joins. Sequence and authorityVersion are independent.
6. Generate synthetic 120s/180s VOD and timestamped live HLS with2s segments/120s DVR. Gateway authorizes manifest/segment access; decode actual media in browser tests.
7. Use immutable all-viewer playback segments and validated intervals. Premium watch time is measured with zero sponsored debit. Sponsored reservations serialize on the account and cover simultaneous rooms.
8. Implement chat, reactions and the quiet purchase banner. Expiry filters deny history before physical cleanup.
9. Publish transactional outbox events through Kafka at least once. Per-sink PostgreSQL receipts dedupe retries; ClickHouse uses replacement semantics and `FINAL`. SMTP retry has a documented acknowledgement/commit duplicate window.
10. Provide sandbox-only operator state, named deterministic fixtures, explicit clock advance, faults and operational/business dashboards. Keep identities, chat and secrets out of diagnostics.
11. Verify Go tests and race detection, real dependency integration, frontend checks, Playwright media flows and measured load. A skip is not a pass. Preserve sanitized evidence and list gaps in [status](22-handoff-status-and-verification.md).
12. Rehearse [the interviewer script](21-interviewer-demo-script.md) only after its prerequisites pass. No production scale/failover claim comes from the single-instance setup.

Docker installation and real container launch were not available at implementation start. Do not install Docker, reset volumes or deploy without the applicable owner authorization. Commands and prerequisites live in the runbook.

---

## Historical TypeScript work order (superseded paths and tool commands)

The following record preserves detailed milestone acceptance criteria and the earlier planning history. Read its product/invariant tests as acceptance requirements; use the active Go paths and commands above.
# Watch Party Implementation Plan

> **For agentic workers:** Use `superpowers:executing-plans` to implement this plan task by task. Use subagents only when the user or applicable instructions authorize them. Steps use checkbox syntax for tracking. Read the linked specification before coding.

**Goal:** Build a reproducible local private Watch Party application and interview demo with strong authority/quota correctness and observable failure behavior.

**Architecture:** A modular Node authority persists transactional state in PostgreSQL, uses Redis only for transient routing, exposes HTTP/WebSocket contracts, and serves a React UI. Mailpit and generated media replace external providers. Production evolution is documented separately.

**Tech Stack:** Node 24, TypeScript, npm workspaces, React/Vite, Fastify, `pg`, `redis`, Zod, HLS.js, Vitest, fast-check, Playwright, Docker Compose, Mailpit, FFmpeg, k6. Resolve compatible current package versions during scaffold, commit a lockfile when authorized, and record exact versions; no guessed version pins in this handoff.

**Final library choices:** [document26](26-technology-stack-and-frameworks.md) selects React19/Vite/React Router/TanStack Query, Tailwind/shadcn UI, Recharts, Fastify5 with cookie/CSRF/header/static/WebSocket plugins, Zod4/type provider, PostgreSQL17 through pg with node-pg-migrate, Redis7.4, Nodemailer, Pino/prom-client/OpenTelemetry, tsx and ESLint. Prometheus/Grafana are an optional local metrics profile. Preserve the existing raw JSON WebSocket protocol and PostgreSQL outbox; do not introduce an ORM, alternate identity platform or independent job queue.

**Spec:** [Scope](02-confirmed-scope-and-glossary.md), [requirements](04-functional-requirements.md), [NFRs](05-non-functional-requirements.md), [contracts](10-http-websocket-and-error-contracts.md), [quota](12-rolling-quota-and-concurrency.md), [tests](17-test-catalog-and-traceability.md).

## Global constraints

- Maximum 100 people per room, including host; preselected verified-email identities only.
- Room and invites expire 24h after creation; seven-day restriction anchored at creation; unused cleanup releases it.
- One device/account/party; account may watch multiple parties simultaneously.
- Non-Premium allowance 86,400,000ms in rolling 2,592,000,000ms; concurrent consumption adds.
- Server-authorized host control, explicit takeover, fenced epoch; pause on authority loss.
- Independent authorityVersion and all-viewer party.authority refresh on host renewal; readiness/intent atomically pauses before renewal; READY alone never resumes.
- Universal validated viewing intervals for Premium and sponsored sessions; immutable title/revision/class segments; only sponsored intervals debit quota.
- Mandatory chat, emoji reactions, quiet banner, 30d identifiable analytics retention, chat deletion at expiry.
- No paid providers, real users, external email, copyrighted platform media, production deployment, or fabricated scale results.
- Use `npm.cmd` on Windows. Docker installation is a prerequisite, not an automatically authorized host modification.
- Preserve these docs; mark actual status/evidence as tasks complete. Do not replace agreed rules with easier demo behavior.

## Repository structure and ownership

```text
apps/api/src/{app.ts,server.ts,config.ts}
apps/api/src/{identity,parties,devices,playback,quota,social,analytics,demo}/
apps/api/src/workers/{outbox.ts,expiry.ts,retention.ts}
apps/web/src/{app.tsx,api.ts,socket.ts}
apps/web/src/features/{auth,party,player,chat,operator,dashboard}/
packages/contracts/src/{index.ts,http.ts,socket.ts,schemas.ts}
packages/domain/src/{clock.ts,errors.ts,intervals.ts,timeline.ts}
db/migrations/
infra/{compose.yaml,compose.test.yaml}
scripts/{db.ts,seed.ts,reset.ts,media.ts,checks.ts}
tests/{helpers,integration,e2e,load}/
media/generated/                    # ignored generated output
artifacts/                         # ignored runtime evidence, sanitized exports only
```

Use domain folders with route/service/repository files only when responsibility warrants them. No obligatory microservice extraction or speculative generic framework. Direct parameterized SQL through `pg` keeps lock/transaction semantics explicit. React routes: `/`, `/invite/:token`, `/auth`, `/party/:id`, `/demo/operator`, `/demo/dashboard`.

## Shared interface contract

Implement/export these before dependent tasks:

```ts
export interface DomainClock { now(): Date }
export interface MonotonicClock { nowMs(): number }
export type Account = { id: string; displayName: string; verifiedEmail: string;
  premium: boolean; entitlementVersion: number };
export type RequestOptions = { idempotencyKey?: string; headers?: Record<string,string> };
export type ApiResult = { status: number; body: Record<string,unknown> };
export interface TestClient {
  account: Account;
  request(method: string, path: string, body?: unknown, options?: RequestOptions): Promise<ApiResult>;
}
export interface TestHarness {
  clients: { hostA: TestClient; hostB: TestClient; guestA: TestClient;
    outsider: TestClient; exhausted: TestClient };
  clock: DomainClock & { advanceMs(ms: number): Promise<void> };
  inspect: { rows(table: string, filters: Record<string,unknown>): Promise<Record<string,unknown>[]> };
  fixture(name: string): Promise<{ partyId: string; secondPartyId?: string;
    invitationTokens: Record<string,string> }>;
  failpoint(name: string, enabled: boolean): Promise<void>;
  close(): Promise<void>;
}
export declare function createHarness(): Promise<TestHarness>;
```

`inspect.rows` is test-only with table/column allowlists; never expose raw SQL through HTTP. Fixture profiles create real matching identities, roster and balances. Tests use HTTP plus direct inspection. A seeded `welcome` guest client is invitation-claimed but not admitted; the email E2E test uses an unclaimed/pending identity so its visible verification is real. Always tear down harness in finally/afterEach, including failed assertions.

### Task 1 — Reproducible workspace and integration harness

**Files:** root `package.json`, `package-lock.json`, `tsconfig.json`, `.gitignore`, `.env.example`; `infra/compose.yaml`, `infra/compose.test.yaml`; `apps/api/src/app.ts`, `apps/api/src/config.ts`; `packages/contracts/src/index.ts`; `packages/domain/src/clock.ts`; `scripts/db.ts`; `tests/helpers/harness.ts`; `tests/integration/health.test.ts`.

**Consumes:** Node/Docker prerequisite and environment contract. **Produces:** npm workspaces/scripts, health endpoints, isolated PostgreSQL test DB, clocks, `createHarness`, validated config. Runtime app port 3001, Vite 5173; Mailpit UI 8025/SMTP 1025; runtime DB 5432, test DB 5433; Redis 6379, test Redis 6380. Bind to loopback.

- [ ] Verify `node --version`, `npm.cmd --version`, `docker version`, `docker compose version`; record missing prerequisites honestly.
- [ ] Scaffold minimal workspaces, config schema, shared types and harness; add `.env`/generated-media/evidence excludes.
- [ ] Add failing health test; run `npm.cmd run test:integration -- tests/integration/health.test.ts`.
- [ ] Start supporting services; implement DB readiness distinct from liveness, graceful shutdown, test DB name guard.
- [ ] Re-run test and typecheck; update runbook with actual versions and startup commands.

```ts
const r = await fetch('http://127.0.0.1:3001/api/v1/health/ready');
expect(r.status).toBe(200);
// In harness use the injected app URL, not a fixed shared production listener.
```

**Acceptance:** fresh setup reaches healthy PostgreSQL/Redis/Mailpit; no real external integration. Review checkpoint: environment and harness verified.

### Task 2 — Schema, transactional repositories, deterministic data

**Files:** `db/migrations/001_core.sql`, `002_quota.sql`, `003_social_analytics.sql`; `apps/api/src/db.ts`; `scripts/seed.ts`, `scripts/reset.ts`; `tests/integration/schema.test.ts`; `tests/helpers/fixtures.ts`.

**Consumes:** Task 1 DB/config. **Produces:** tables/constraints from document 09, deterministic fixtures, transaction wrapper and safe reset.

- [ ] Write constraint tests for duplicate invitations/device keys, negative duration and invalid reservation totals; prove rejection before service code exists.
- [ ] Implement parameterized migrations and seed profiles with UUIDv5 IDs, real cooldown-compatible creators, interval fixtures.
- [ ] Implement reset only when `DEMO_MODE=true` and DSN database name equals `watch_party_demo` or `watch_party_test`; prompt/confirmation inside reset command required for non-test demo reset, never broad filesystem cleanup.
- [ ] Run `npm.cmd run db:migrate`, `npm.cmd run seed`, then `npm.cmd run test:integration -- tests/integration/schema.test.ts`.

Core constraint example:

```sql
CHECK (expires_at = created_at + interval '24 hours');
CHECK (reserved_ms > 0 AND settled_ms >= 0 AND settled_ms <= reserved_ms);
CREATE UNIQUE INDEX invitations_party_email ON invitations(party_id, email_key);
```

**Acceptance:** invalid state rejected by DB, reset repeatable with new demoRunId. Review checkpoint: schema matches lifecycle/quota needs.

Include playback_sessions and the review-corrected usage_intervals schema from document09. Prove immutability/content FK checks, Premium zero-charge constraints and session/ordinal uniqueness before report endpoints. Record authorityVersion, lastHostMediaSequence/readiness and immutable reservation content identity in initial migrations; no migration of nonexistent app data is needed.

Also enforce one open playback segment per party/account with a partial unique index. Session-open is serialized read-or-create and different request keys return the same current segment. Test TC-OBS-006 and non-overlapping close/open cutovers before accepting interval routes; per-session dedupe alone is insufficient.

### Task 3 — Identity and private invitations

**Files:** `apps/api/src/identity/{routes.ts,service.ts,repository.ts,email.ts}`; `apps/api/src/parties/invitations.ts`; `packages/contracts/src/{http.ts,schemas.ts}`; `apps/web/src/features/auth/AuthPage.tsx`; `apps/web/src/features/party/InvitePage.tsx`; `tests/integration/identity.test.ts`, `invitations.test.ts`; `tests/e2e/invitation.spec.ts`.

**Consumes:** tables, config, Mailpit. **Produces:** auth/session endpoints, invitation redeem/reissue contract, verified `Account`, authenticated HTTP/socket guards.

- [ ] Implement TC-ID-001–004/TC-INV-002–004 as failing tests.
- [ ] Implement cryptographic code/token generation, hashed storage, email HMAC lookup, 10m expiry, attempt/resend limits, HTTP-only cookie, CSRF/Origin checks.
- [ ] Make outsider responses generic, preserve return invitation through verification, redact tokens/referrers/history.
- [ ] Run `npm.cmd run test:integration -- tests/integration/identity.test.ts tests/integration/invitations.test.ts` and `npm.cmd run test:e2e -- tests/e2e/invitation.spec.ts`.

```ts
const h = await createHarness();
const f = await h.fixture('welcome');
const denied = await h.clients.outsider.request('POST', '/api/v1/invitations/redeem',
  { token: f.invitationTokens.guestA }, { idempotencyKey: 'wrong-email' });
expect(denied.status).toBe(404);
```

**Acceptance:** real local email verification works; forwarded invite fails; no private metadata leak. Always `await h.close()` in teardown.

### Task 4 — Creation, admissions, cleanup, and cooldown races

**Files:** `apps/api/src/parties/{routes.ts,service.ts,repository.ts}`; `apps/web/src/features/party/{CreateParty.tsx,PartyLobby.tsx}`; `tests/integration/party-lifecycle.test.ts`; `tests/integration/party-races.test.ts`.

**Consumes:** verified identity, migrations. **Produces:** party create/get/cancel/end/admit API, fixed roster, creator guard, durable outbox domain rows.

- [ ] Add TC-INV-001/005 and TC-PAR-001–009/TC-DEV-001, including barriers for concurrent create and cancel/join.
- [ ] Use lock order creator guard → party → invite/membership; canonicalize roster, reject self/duplicates/100 invitees before write.
- [ ] Implement atomic usedAt and guard release semantics; expiry checked on every route, not just worker.
- [ ] Re-run `npm.cmd run test:integration -- tests/integration/party-lifecycle.test.ts tests/integration/party-races.test.ts` until both valid race outcomes are proven.

```ts
const h = await createHarness();
const f = await h.fixture('welcome');
const r = await h.clients.hostA.request('POST', `/api/v1/parties/${f.partyId}/cancel`,
  { expectedStatus: 'ACTIVE_UNUSED' }, { idempotencyKey: 'cancel-unused' });
expect(r.status).toBe(200);
expect((await h.inspect.rows('creator_guards', { account_id: h.clients.hostA.account.id })).length).toBe(0);
```

**Acceptance:** no used party with released cooldown under 100 repeated interleavings. Do not hold transaction during email/media calls.

### Task 5 — Leases, sockets, host fencing, server timeline

**Files:** `apps/api/src/devices/{service.ts,repository.ts}`; `apps/api/src/playback/{routes.ts,socket.ts,authority.ts}`; `packages/domain/src/timeline.ts`; `packages/contracts/src/socket.ts`; `tests/integration/devices.test.ts`, `host-authority.test.ts`; `tests/unit/timeline.test.ts`.

**Consumes:** admission, clocks, DB, Redis. **Produces:** device transfer/renewal, authenticated sockets, canonical snapshots, ordered commands, current host epoch.

- [ ] Add TC-DEV-002–005/TC-HOST-001–004/TC-PLAY-003 before implementation.
- [ ] Add TC-HOST-005/006 and TC-PLAY-007/008: 60s unchanged-command renewal, lost buffering PAUSE with successful renewals, reordered same-sequence authority versions, stale pre-seek host report.
- [ ] Validate Origin and first-frame device proof; renew host lease <=5s with fenced epoch; publish only committed snapshots.
- [ ] Compute timeline anchors and cutoff on authority lapse; transfer stays paused, explicit PLAY resumes.
- [ ] Persist independent authorityVersion and monotone HostMediaReport; renewals commit readiness/intent PAUSED before deadline extension, then publish complete party.authority to every current viewer. Reject stale report/version/observedSequence; unchanged command sequence must not suppress guest freshness. READY alone cannot resume.
- [ ] Implement snapshot recovery after Redis/backend interruption; ignore old epochs/revisions; bounded frame/pending queue limits.
- [ ] Run `npm.cmd run test:unit -- tests/unit/timeline.test.ts` and `npm.cmd run test:integration -- tests/integration/devices.test.ts tests/integration/host-authority.test.ts`.

Timeline unit vector: PLAYING at position 10,000ms, elapsed 2,000ms, rate1 →12,000ms; PAUSED same elapsed →10,000ms. Clamp at duration and authority deadline.

**Acceptance:** simultaneous transfer has one winner; old host commands never mutate snapshot; different rooms remain independently usable. Healthy Premium/sponsored viewers do not falsely pause across repeated leases; dropped buffering PAUSE is repaired by next renewal or last deadline. Pre-seek reports cannot overwrite a newer anchor.

### Task 6 — Browser VOD and synchronization

**Files:** `apps/web/src/features/player/{Player.tsx,sync.ts,clock.ts,usePlaybackGate.ts}`; `apps/web/src/{api.ts,socket.ts}`; `scripts/media.ts`; `apps/api/src/playback/catalog.ts`; `tests/e2e/vod.spec.ts`, `host-transfer.spec.ts`; `tests/unit/sync.test.ts`.

Also create `apps/api/src/playback/measurement.ts`, `apps/web/src/features/player/measurement.ts` and `tests/integration/playback-measurement.test.ts`. Implement server-bound session creation and common interval ingestion from document10, initially exercising the Premium path; Task8 supplies the sponsored budget branch. Preserve the same interface/dedupe path, not separate Premium analytics and sponsored accounting producers.

**Consumes:** snapshot/socket contract and sample media. **Produces:** actual HTML video playback, host controls, guest sync/readiness UI, local media preparation.

- [ ] Generate synthetic clip(s), record FFmpeg version/hash, configure same-origin media proxy/MIME behavior.
- [ ] Write browser tests for play/pause/seek, late load, autoplay denial, buffering, host transfer and content end.
- [ ] Implement clock midpoint estimate, readiness gate, drift thresholds, guest-control restrictions, visible pause/error reasons.
- [ ] Consume party.authority using epoch/authorityVersion independently of timeline sequence. Send latest host readiness/intent and observedSequence on every renewal; explicit PLAY names latest ready mediaSequence. Report immutable-session Premium intervals and reject pre-seek anchors; moving the media position does not charge skipped time.
- [ ] Run `npm.cmd run test:unit -- tests/unit/sync.test.ts` then `npm.cmd run test:e2e -- tests/e2e/vod.spec.ts tests/e2e/host-transfer.spec.ts`.

Browser assertion: poll host/guest `video.currentTime` after readiness until absolute drift <=2s; assert completion within 5s. If autoplay denied, assert visible start button and no falsely counted playback.

**Acceptance:** Premium media variants of TC-PLAY-001–008 demonstrate actual decoding and no guest-independent timeline. Premium duration is durably measured with zero sponsored debit. Sponsored and debit-specific assertions complete only after Task8 provides real reservations; do not mark whole mixed-entitlement cases passed or ship an allow-all temporary gate.

Cross-milestone acceptance: Task5 verifies renewal/fencing contracts and Task6 verifies Premium media/measurement paths. Mixed sponsored/Premium browser assertions in TC-HOST-005 and TC-PLAY-008 complete only after Task8; do not mark those complete from Premium-only runs. Task8 reruns VOD/host-transfer tests alongside quota tests using both entitlement classes.

### Task 7 — Live HLS and DVR behavior

**Files:** `apps/web/src/features/player/live.ts`; `apps/api/src/playback/live.ts`; `scripts/media.ts` live subcommand; `tests/e2e/live.spec.ts`; `tests/unit/live-map.test.ts`.

**Consumes:** generated source, HLS.js, shared timeline. **Produces:** real rolling live playlist with program dates, mapping/revision recovery.

- [ ] Add mapping unit vectors and TC-LIVE-001/002 browser tests.
- [ ] Generate 2s segments/120s window; map program timestamp to seekable presentation range.
- [ ] Implement delayed-host follow, invalid DVR pause, feed restart detection/revision and explicit resync.
- [ ] Run `npm.cmd run media:live`, then `npm.cmd run test:e2e -- tests/e2e/live.spec.ts`.

**Acceptance:** guest follows host 20s behind edge; out-of-window target does not cause seek loop; restart cannot apply unrelated old timeline.

### Task 8 — Account-wide quota reservations and settlement

**Files:** `packages/domain/src/intervals.ts`; `apps/api/src/quota/{routes.ts,service.ts,repository.ts,permits.ts}`; `apps/web/src/features/player/quota.ts`; `tests/unit/quota-window.test.ts`, `quota-properties.test.ts`; `tests/integration/quota-races.test.ts`; `tests/e2e/quota.spec.ts`.

**Consumes:** account identity, device epoch, current authority, migrations. **Produces:** reserve/settle/balance routes, signed bounded permit, safe usage reports and cross-party quota notifications.

Task8 extends Task6's common `measurement.ts` ingestion with sponsored settlement inside its account transaction. Contract types HostMediaReport, PlaybackSession, PlaybackIntervalInput and Permit come from document10. Bind every permit to server-derived playbackSessionId/contentId/revision/class; use one canonical interval service for `/playback-sessions/:id/intervals` and the permit adapter. Ordinal is per session interval, not reset for each permit; normalize batches to consecutive ordinals and compare canonical interval content across adapters.

- [ ] Write exact rolling-overlap vectors and TC-Q-001–010 plus randomized invariant tests. Add TC-OBS-002–006 for mixed/Premium durations, delayed title-A settlement, sponsored-to-Premium cutover and duplicate session creation.
- [ ] Implement per-account row lock, request dedupe, disjoint reservation, non-overlap chained permit windows, partial settlement and safe uncertain expiry.
- [ ] Connect sponsored browser playback to real permits and the same universal interval reporter; stop on deadline independently of pushed exhaustion event. Premium reports remain zero-charge.
- [ ] Add client buffered/paused accounting, correct device fencing, Premium upgrade/downgrade behavior.
- [ ] Close immutable content/class/device segment at server cutover. Accept late original reports only before cutoff, retain original contentId/class, and dedupe common/permit-adapter retries into one interval/event/debit.
- [ ] Run `npm.cmd run test:unit -- tests/unit/quota-window.test.ts tests/unit/quota-properties.test.ts`, `npm.cmd run test:integration -- tests/integration/quota-races.test.ts`, and `npm.cmd run test:e2e -- tests/e2e/quota.spec.ts`.

```ts
// Pure overlap function contract: overlapMs(start:number,end:number,windowStart:number,now:number):number.
expect(overlapMs(0, 120_000, 60_000, 180_000)).toBe(60_000);
expect(overlapMs(0, 60_000, 60_000, 180_000)).toBe(0);
```

Race acceptance: with 3,000ms available, concurrent awarded sum <=3,000ms and settlement retries do not change final total. Browser acceptance: two rooms consume shared final 10s and stop while chat remains.

### Task 9 — Chat, reactions, and banner/purchase simulation

**Files:** `apps/api/src/social/{service.ts,socket.ts,repository.ts}`; `apps/web/src/features/chat/ChatPanel.tsx`; `apps/web/src/features/party/PremiumBanner.tsx`; `apps/api/src/demo/purchases.ts`; `tests/integration/social.test.ts`, `conversion.test.ts`; `tests/e2e/social.spec.ts`.

**Consumes:** membership/device auth, socket envelopes, entitlement. **Produces:** chat/reaction events/history and synthetic purchase adapter.

- [ ] Add TC-SOC-001–004/TC-CONV-001 with XSS, flood, dedupe, room isolation and expiry.
- [ ] Persist chat before ack/broadcast; fixed emoji allowlist/rates; render escaped text and clear rate-limit UI.
- [ ] Quiet banner; simulated idempotent purchase increments entitlement version; no actual checkout credentials.
- [ ] Purchase/entitlement change closes the current sponsored measurement segment at server cutover and opens Premium classification; verify 30s sponsored +30s Premium yields 60s watch time and 30s debit (TC-OBS-005).
- [ ] Run `npm.cmd run test:integration -- tests/integration/social.test.ts tests/integration/conversion.test.ts` and `npm.cmd run test:e2e -- tests/e2e/social.spec.ts`.

**Acceptance:** exhausted guest chats; purchase restores future Premium playback; no cross-room message or real payment.

### Task 10 — Outbox, analytics, expiry, and retention

**Files:** `apps/api/src/workers/{outbox.ts,expiry.ts,retention.ts}`; `apps/api/src/analytics/{events.ts,consumer.ts,queries.ts}`; `apps/web/src/features/dashboard/Dashboard.tsx`; `tests/integration/outbox.test.ts`, `retention.test.ts`.

**Consumes:** domain outbox, event dictionary. **Produces:** idempotent event consumption, dashboard aggregates, cleanup/recovery, privacy evidence.

- [ ] Add TC-OBS-001/TC-RET-001/002 with duplicate replay and stopped workers.
- [ ] Enforce event schemas/allowlist; outbox batch claims and retry; no chat/raw identity payload.
- [ ] Derive watch time/group overlap from all common validated intervals, including Premium host/guest. Persist immutable content/revision/class in event envelope; process interval corrections by original interval ID/version rather than adding a second viewing period. Run TC-OBS-002–005 after consumer startup as well as common-adapter TC-Q-010.
- [ ] Expiry enforcement remains in request/lease gates; workers only materialize terminal state/delete eligible records.
- [ ] Implement 30d retention and no expired linkage resurrection; publish deletion/lag counters.
- [ ] Run `npm.cmd run test:integration -- tests/integration/outbox.test.ts tests/integration/retention.test.ts`.

**Acceptance:** worker outage does not stop ordinary playback until bounded storage exhaustion; replay counts once; expired chat never readable.

### Task 11 — Operator UI and failure scenarios

**Files:** `apps/api/src/demo/{routes.ts,scenarios.ts,faults.ts}`; `apps/web/src/features/operator/OperatorPage.tsx`; `tests/integration/operator.test.ts`; `tests/e2e/operator.spec.ts`; `tests/load/{smoke.js,create.js,reconnect.js,quota-contention.js}`.

**Consumes:** complete app, clocks, seed profiles. **Produces:** named reset/scenario/advance/fault controls and repeatable failure/load runs.

- [ ] Add TC-DEMO-001/TC-FAIL-001–003 and remote/unauthorized operator rejection.
- [ ] Implement operator-key + loopback + demo-mode gating, visible SANDBOX/run ID, scenario timelines and invariant inspector.
- [ ] Expose authorityVersion/readiness/guest-accepted deadline, universal session title/class and zero-charge Premium intervals. Add lost immediate PAUSE with successful renewals, delayed old-title report, and reorder-authority-version failpoints from document20.
- [ ] Implement forward-only domain clock; advancing time revokes active demo permits/leases before resuming. Real transport/media time remains separate.
- [ ] Real dependency stop/start remains explicit Compose operation; UI module failpoints clearly labeled simulations.
- [ ] Run operator E2E, load smoke, and dependency-failure tests; store actual reports.

**Acceptance:** test failures visible, no fake successful state, fault recovery repeatable without manual SQL.

### Task 12 — Final verification and interview rehearsal

**Files:** update docs 19–22 with actual setup/output; `scripts/checks.ts`; Playwright config; sanitized `artifacts` export instructions.

**Consumes:** all prior tasks. **Produces:** verified demo, evidence manifest, honest limitations and next-agent handoff.

- [ ] Run `npm.cmd run typecheck`, `npm.cmd run test:unit`, `npm.cmd run test:integration`, `npm.cmd run test:e2e`, `npm.cmd run test:load:smoke`.
- [ ] Search logs/events/artifacts for seeded canary email/token/chat leakage, verify document links and requirement coverage.
- [ ] Fresh reset and rehearse 15m and 5m demo scripts; record actual UI paths and timings.
- [ ] Mark production scale/AZ/region tests unverified; remove any claim that local containers prove global reliability.
- [ ] Update status by requirement/test ID; report failures rather than writing “all passed” from intent.

## Review and execution rules

Each task follows failing test → observed failure → minimal implementation → passing targeted checks → review. Review checkpoint does not require repeatedly asking the owner to approve already authorized routine work. Fix inconsistencies within agreed scope, ask only before new product decisions/external integrations/destructive changes.

The current delivery has not run these commands because it contains no application. Do not create fake logs, sample green CI output, or an invented performance report. Commits/branches/worktrees are the executing agent's workflow subject to workspace permissions and user authority; this handoff does not authorize publishing.
