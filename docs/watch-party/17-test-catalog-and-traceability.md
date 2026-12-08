# Test strategy, case catalog, and traceability

## Test layers and evidence

- **U:** Vitest pure-domain tests with fake authoritative clock and deterministic randomness.
- **I:** Vitest integration tests against real PostgreSQL/Redis/Mailpit in test Compose; real transactions, not mocked concurrency.
- **B:** Playwright isolated contexts, actual media, real backend; Chromium primary, Edge manual rehearsal.
- **L:** k6/socket synthetic load; no claim of actual video decoding unless explicitly tested.
- **O:** operator/manual evidence or production provisioning validation.

Every automated case sets a fixed domain clock, seeds a named fixture, executes the actions below, asserts UI/API plus authoritative rows/events, and records case ID. Expect denied operations to leave no partial mutations. Test commands are specified in [implementation](18-implementation-plan.md) and [operations](19-local-setup-and-runbook.md).

## Identity and invitation cases

| Case | Requirements | Setup/actions | Expected outcome | Layer |
|---|---|---|---|---|
| TC-ID-001 | FR-ID-001 | Open welcome invite signed out, request code, verify in Mailpit, return | No private metadata before auth; correct room offered after verification | I/B |
| TC-ID-002 | FR-ID-002 | Reuse code; advance exactly 10m; submit five wrong codes; test resend limits | Single success only; expired/locked rejected; limits return retry hints | U/I |
| TC-ID-003 | FR-ID-003 | outsider logs in then opens guestA token | Denied; no membership/usedAt/title/roster disclosure | I/B |
| TC-ID-004 | FR-ID-004 | Forge account field/cookie, invalid socket Origin, CSRF-less mutation | Rejected; HTTP-only session validated; no identity injection | I |
| TC-INV-001 | FR-INV-001 | Create with 99 distinct guests, 100 guests, duplicates/case variants, own email | 99 accepted (=100 total); invalid lists reject atomically | U/I |
| TC-INV-002 | FR-INV-002 | Inspect database/logs and expire token | Hash only; no raw token leak; expired grant denied | I |
| TC-INV-003 | FR-INV-003 | Concurrent redeem same token from matching account; attempt other account | One claim, idempotent matching replay; no hijack | I |
| TC-INV-004 | FR-INV-004 | Reissue same invite, reuse old token, attempt roster replacement | Old token invalid, same expiry/identity; no roster mutation route | I |
| TC-INV-005 | FR-INV-005 | Stop email worker during create, retry create, restart worker | One room/roster/cooldown; eventual one logical delivery with retry history | I |

## Party lifecycle and device cases

| Case | Requirements | Setup/actions | Expected outcome | Layer |
|---|---|---|---|---|
| TC-PAR-001 | FR-PAR-001 | Non-Premium create; Premium create; entitlement expires before commit | Only authorized create commits, denial has no guard/room | I |
| TC-PAR-002 | FR-PAR-002 | 20 simultaneous create retries same key; same key changed body; different key | One room, changed-body conflict, cooldown blocks different room | I |
| TC-PAR-003 | FR-PAR-003 | Used historical room, create at 7d-1ms and exact 7d | Deny then allow; UTC elapsed not calendar week | U/I |
| TC-PAR-004 | FR-PAR-004 | At 24h-1ms then exactly 24h, worker stopped, API/socket/permit attempts | No access at boundary; timers stop; row presence irrelevant | U/I/B |
| TC-PAR-005 | FR-PAR-005 | Host joins alone, wrong guest denied, invited exhausted guest admitted | Only successful guest admission sets immutable usedAt | I |
| TC-PAR-006 | FR-PAR-006 | Cancel unused then recreate; cancel used then recreate | Unused release succeeds; used keeps original seven-day guard | I/B |
| TC-PAR-007 | FR-PAR-007 | Barrier-run cancel and first admission 100 iterations | Exactly valid winner semantics; never used room with released guard | I |
| TC-PAR-008 | FR-PAR-008 | outsider enumerates GET/socket/list/link preview | Generic denial, no searchable private metadata or roster emails | I |
| TC-PAR-009 | FR-PAR-009 | End used room, delayed old commands/rejoin, inspect guard | All stopped, terminal stable, cooldown retained | I/B |
| TC-DEV-001 | FR-DEV-001 | Full roster admissions, leave/rejoin, account on another device | <=100 unique identities, no freed replacement slot | I/L |
| TC-DEV-002 | FR-DEV-002 | Same account same party two browser device sessions; cloned ID in two tabs | Different ID needs transfer; cloned ID cannot own two playback generations | I/B |
| TC-DEV-003 | FR-DEV-003 | Race two expected-epoch transfers, old socket sends | One winner, old epoch rejected, lease unique | I/B |
| TC-DEV-004 | FR-DEV-004 | guestA in hostA and hostB rooms on separate contexts | Both admitted, timelines/chat independent, one shared quota | I/B |
| TC-DEV-005 | FR-DEV-005 | Disconnect old device, transfer elsewhere, reconnect old socket | No implicit takeover; fresh snapshot only for valid device | I/B |

## Playback cases

| Case | Requirements | Setup/actions | Expected outcome | Layer |
|---|---|---|---|---|
| TC-HOST-001 | FR-HOST-001 | Guest submits PLAY; host submits valid command; spoof timestamp | Guest denied; server epoch/sequence/time canonical | I |
| TC-HOST-002 | FR-HOST-002 | Drop host packets without clean close, wait lease deadline | Guests paused <=5s lease +1s browser tolerance; paused anchor at cutoff | I/B |
| TC-HOST-003 | FR-HOST-003 | Takeover while delayed old SEEK/PLAY queued | New epoch unique, paused until new PLAY, stale commands rejected | I/B |
| TC-HOST-004 | FR-HOST-004 | Revoke host entitlement, then restore | All sponsored playback pauses, same room/expiry survives | I/B |
| TC-HOST-005 | FR-HOST-005 | Healthy host renews for 60s without playback commands; Premium and sponsored guests active; then stop renewals | Guests accept higher authorityVersion with unchanged sequence and keep playing; stop by last five-second deadline after loss | I/B |
| TC-HOST-006 | FR-HOST-006 | Drop immediate buffering PAUSE and host.media, retain renewals carrying BUFFERING; then report READY | Next renewal commits PAUSED before deadline extension for all guests; stale READY rejected; recovery stays paused until explicit PLAY | I/B |
| TC-PLAY-001 | FR-PLAY-001 | Host play/pause/seek/change title; guest tries controls | All authoritative snapshots ordered, guest cannot override | I/B |
| TC-PLAY-002 | FR-PLAY-002 | Join at host position 40s, delay load 3s, deny autoplay | Seek current readiness target (~43s), explicit start syncs, not stale 40s | B |
| TC-PLAY-003 | FR-PLAY-003 | Reorder seq 5 then 4; old epoch; skip seq; reconnect | Old ignored, gap gets current snapshot, no control replay | U/I/B |
| TC-PLAY-004 | FR-PLAY-004 | Inject +/-0.2s, +/-0.8s, +/-3s drift | No action / rate correction / seek; convergence measured after readiness | U/B |
| TC-PLAY-005 | FR-PLAY-005 | Buffer guest, buffer host, resume each | Guest local pause/catchup; host shared pause; buffered duration excluded confirmed quota | B |
| TC-PLAY-006 | FR-PLAY-008 | Reach VOD end, select next title, send old-revision event | Room alive, new revision, old event ignored | B |
| TC-PLAY-007 | FR-HOST-005 | Deliver same-sequence newer authorityVersion, then older version; drop PAUSE broadcast and deliver later full authority snapshot | Deadline refresh accepted without sequence change; no deadline/state regression; later snapshot repairs lost pause | U/I/B |
| TC-PLAY-008 | FR-PLAY-001, FR-PLAY-004, FR-Q-002 | Host seeks VOD forward/backward and while paused; delay pre-seek report; repeat seek inside/outside live DVR | Guests follow accepted target; old observedSequence cannot overwrite anchor; same title segment persists; actual seconds only charged; DVR denial explicit | U/I/B |
| TC-LIVE-001 | FR-PLAY-006 | Host 20s behind live; guest joins; seek outside 120s DVR | Guests follow timestamp; out-of-range paused/resync, no invalid loop | B |
| TC-LIVE-002 | FR-PLAY-007 | Restart feed/discontinuity with delayed manifest | Mapping refreshed/revision incremented; no unrelated timestamp seek | I/B |

## Allowance cases

| Case | Requirements | Setup/actions | Expected outcome | Layer |
|---|---|---|---|---|
| TC-Q-001 | FR-Q-001 | Zero/full/partial-overlap intervals, exact now-30d and now boundaries | Integer overlap matches formula, never calendar reset | U/I |
| TC-Q-002 | FR-Q-002 | Two 60s concurrent streams; one buffers/pauses for part | 120s if both play; exclude stopped time, separate reservations visible | U/I/B |
| TC-Q-003 | FR-Q-003 | 1,000 concurrent reserve requests with 3s remaining + duplicate keys | Sum grants <=3s; duplicate returns same; no negative balance | I |
| TC-Q-004 | FR-Q-004 | Request 60s, near expiry/host lease deadline, quota unavailable | <=5s/remaining authority grant; no grant on uncertain authority | I |
| TC-Q-005 | FR-Q-005 | Crash after reserve/commit/settle ack; late/duplicate/out-of-order reports | No double spend/charge, safe reclaim, uncertain usage explicit | I |
| TC-Q-006 | FR-Q-006 | Two parties share final 10s; drop quota notification | Sum consumption <=10s authorized; each expires; chat remains | I/B |
| TC-Q-007 | FR-Q-007 | Rolling fixture, advance 30s then 60s, retry exhausted session | Old contribution 60→30→0s; allowance restored, no reset | U/I/B |
| TC-Q-008 | FR-Q-008 | Upgrade exhausted guest; Premium guest plays; downgrade again | Future unmetered Premium, old usage intact, downgrade rechecks window | I/B |
| TC-Q-009 | FR-Q-009 | Forge future/old times, oversized interval, wrong account/epoch, overlapping ordinal | Rejected/clipped per contract; no minted/refunded budget from client claims | I |
| TC-Q-010 | FR-OBS-002, FR-Q-003, FR-Q-005 | Submit one sponsored interval through common session route and permit adapter concurrently, then retry | Same session/ordinal/range yields one row, one charge, one watch event; changed content conflicts; array ordinals advance across permits | I |
| TC-Q-011 | FR-Q-001, FR-Q-007 | Watch23h55m fromJan1 00:00, stop29d23h56m, resumeJan31 23:51 with stale cached5m; continue4m then5m | Fresh available balance23h56m at resume; old4m ages out while new4m enters, still23h56m; after5m balance23h55m; no fixed reset/cached grant | U/I |

## Social, privacy, metrics, demo

| Case | Requirements | Setup/actions | Expected outcome | Layer |
|---|---|---|---|---|
| TC-SOC-001 | FR-SOC-001 | XSS text, emoji/RTL, 2000/2001 code points, outsider send, room B token | Text inert; limits/auth correct; no cross-room delivery | U/I/B |
| TC-SOC-002 | FR-SOC-002 | Send 5 then sixth in 10s, retry duplicate, cross boundary | Five accepted, sixth limited, duplicate same ID, next window resumes | I/B |
| TC-SOC-003 | FR-SOC-003 | Unknown emoji, reaction flood, overload toggle | Allowlist/limits, coalescing/drop without core playback failure | I/B |
| TC-SOC-004 | FR-SOC-004 | Reconnect history, expire while worker down | Deduped ordered history only before expiry; no expired data | I/B |
| TC-CONV-001 | FR-CONV-001 | Banner visibility/click, synthetic purchase twice, exhausted guest upgrade | One purchase, labeled demo, entitlement immediate, no real charge | I/B |
| TC-OBS-001 | FR-OBS-001 | Stop analytics consumer, perform domain writes, restart/replay twice | Domain continues within storage bounds; one analytic count/event; no raw identity/chat | I |
| TC-OBS-002 | FR-OBS-002 | Premium host and sponsored guest each produce 60s confirmed intervals on one title | 120 viewer-seconds, 60s two-account overlap; only guest charges 60s; no Premium permit needed | I/B |
| TC-OBS-003 | FR-OBS-002 | Premium host and Premium guest each play 60s in an all-Premium party | Same 120 viewer-seconds/group overlap; zero sponsored debit/reservation; canonical events present | I/B |
| TC-OBS-004 | FR-OBS-003 | Guest plays A 10s, switches to B 5s, then A's old report arrives | Per-account A=10s/B=5s, immutable original content/class; post-cutover A time rejected, no lookup of current title | I |
| TC-OBS-005 | FR-OBS-003 | Guest plays title A sponsored 30s, upgrades, plays Premium 30s; settle old segment late | Total confirmed 60s, sponsored debit 30s; old title/class preserved; no overlap across server upgrade cutover | I |
| TC-OBS-006 | FR-OBS-002 | 100 concurrent session opens for same party/account with distinct keys; report same playing interval through returned IDs; close/reopen at cutover | One canonical open ID, one interval/event/debit; old/new segments do not overlap; another party may open independent concurrent session | I |
| TC-RET-001 | FR-RET-001 | Events at 30d-1ms/exact 30d; old mapping, cache, replay, restore fixture | Expired identifiable records inaccessible/erased; no identity resurrection | I |
| TC-RET-002 | FR-RET-002 | Expire chat, crash cleanup mid-batch, restart | Immediate invisible; eventual physical delete, no wrong-party deletion | I |
| TC-DEMO-001 | FR-DEMO-001 | Repeat reset/seed, change domain time, try remote/operator unauthenticated route | Stable fixtures/new run ID; no real-time timer corruption; operator inaccessible remotely | I/B |

## Cross-cutting and production verification

| Case | Requirements | Action and pass condition | Layer |
|---|---|---|---|
| TC-PROP-001 | NFR-Q-001, INV-09/10/11 | fast-check seeded sequences start/reserve/settle/retry/transfer/expire; budget invariants after every step | U/I |
| TC-PROP-002 | NFR-C-001/003, INV-03/06/14 | Random lifecycle interleavings; no impossible authority/cooldown state | U/I |
| TC-FAIL-001 | NFR-C-003/004/005, NFR-R-004 | Stop DB; no new authority/permits; existing deadlines stop clients; same-key retries after restore | I/B |
| TC-FAIL-002 | NFR-C-006, NFR-R-005 | Stop Redis; degraded fan-out, bounded lease behavior, snapshot recovery without replay | I/B |
| TC-FAIL-003 | NFR-R-005/006 | Backend restart/reconnect storm; jitter, no duplicate durable actions, old owner fenced | I/L |
| TC-LOAD-001 | NFR-SCALE-001/002, NFR-P-* | Smoke/full-room/create/join profiles, publish actual p95/p99/errors and resource envelope | L |
| TC-LOAD-002 | NFR-SCALE-003/004 | All rooms same content; injected dependency saturation; core authority preserved ahead of new creation | L/O |
| TC-RECOVERY-001 | NFR-R-001/002/003 | Production AZ/region drills; compare acknowledged writes and recovery time; not locally certified | O |
| TC-SEC-001 | NFR-SEC-001/002/003 | Search all outputs for canary token/email/chat; CSRF/Origin/frame/pagination fuzz | I |
| TC-SLO-001 | NFR-A-001/002/003, NFR-OBS-001/002 | Synthetic failures counted in correct SLI/alerts, invalid input excluded, dependency outage counted | I/O |

## NFR verification map

| Requirements | Verification |
|---|---|
| NFR-C-001–005 | Lifecycle/device/quota race cases and TC-FAIL-001/003 |
| NFR-C-006–007 | TC-SOC-002/003, TC-OBS-001, TC-FAIL-002 |
| NFR-A-001–003 | TC-SLO-001 with production monthly measurement; local error injection validates accounting only |
| NFR-P-001–007 | TC-LOAD-001 and browser timestamp measurements; full peak target remains production validation |
| NFR-SYNC-001–002 | TC-PLAY-002/004/005, TC-HOST-002 |
| NFR-Q-001–002 | TC-PROP-001, TC-Q-003/006 and actual player deadline tests |
| NFR-SCALE-001–005 | TC-LOAD-001/002; inspect no media bytes on party sockets; distributed capacity unverified locally |
| NFR-R-001–003 | TC-RECOVERY-001, explicitly infrastructure-dependent |
| NFR-R-004–006 | TC-FAIL-001/003 and stale command tests |
| NFR-SEC-001–003 | TC-ID-004, TC-INV-002, TC-SEC-001 |
| NFR-RET-001 | TC-RET-001/002; backup behavior separately reviewed |
| NFR-OBS-001–002 | TC-OBS-001, TC-SLO-001 and invariant alerts |
| NFR-TEST-001 | TC-DEMO-001, TC-PROP-001/002, deterministic CI/test harness |

## Concrete race assertion

Integration tests must query the database after both racing promises settle. A test that only expects one HTTP 409 is insufficient if the transaction incorrectly released a used guard. Browser tests must inspect actual `HTMLVideoElement.currentTime`, ready state, and snapshot epoch, not only text labels.

```ts
// Helpers are defined by the implementation-plan harness contract.
const h = await createHarness();
const f = await h.fixture('welcome');
const results = await Promise.all([
  h.clients.hostA.request('POST', `/api/v1/parties/${f.partyId}/cancel`,
    { expectedStatus: 'ACTIVE_UNUSED' }, { idempotencyKey: 'race-cancel' }),
  h.clients.guestA.request('POST', `/api/v1/parties/${f.partyId}/admissions`,
    { deviceSessionId: 'device-a' }, { idempotencyKey: 'race-admit' }),
]);
const [state] = await h.inspect.rows('parties', { id: f.partyId });
const guards = await h.inspect.rows('creator_guards', { account_id: h.clients.hostA.account.id });
expect(state.used_at != null && guards.length === 0).toBe(false);
expect(results.some(r => r.status === 200)).toBe(true);
await h.close();
```

## Exit gates

Unit/integration suites pass; all browser happy-path and critical privacy/authority/quota/expiry cases pass; load smoke report stored; no secret/canary leak; requirement IDs fully mapped; fresh reset + demo rehearsal succeeds. Production-scale and regional SLO tests remain explicitly unverified until real infrastructure exists. “All corner cases” means this documented systematic catalog plus residual risks, not a claim of exhaustive proof over all possible systems behavior.
