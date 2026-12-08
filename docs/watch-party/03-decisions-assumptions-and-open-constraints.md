# Decision register

**U** = directly established by user. **D** = selected implementation default. **E** = external constraint, not an excuse to block the local demo. Change this register and dependent tests together.

| ID | Kind | Decision and rationale | Alternative / consequence |
|---|---|---|---|
| D-01 | U | Premium creators sponsor invited guests; measure acquisition/content interest/conversion | Not unrestricted account Premium |
| D-02 | U | Room lifetime 24h from creation | Replaces earlier first-join ambiguity |
| D-03 | U | 100 total people including host | Replaces 100 guests + host assumption |
| D-04 | U | Frozen private invitation identities verified by email | Generic forwarded link alone grants nothing |
| D-05 | U | Rolling 7d creation restriction from creation; unused cleanup permits replacement | Calendar-week reset rejected |
| D-06 | D | Used room cleanup does not release cooldown | Otherwise cancellation bypasses restriction |
| D-07 | U | First guest admission marks used | Does not wait for meaningful watch time |
| D-08 | U | One host device per party; explicit creator takeover, guests pause | No guest host election |
| D-09 | U | One device per account per party, multiple parties simultaneously | Global one-session ban explicitly rejected |
| D-10 | U | 24 playback hours / rolling 30d account-wide; concurrent sessions add | Room-specific quota rejected |
| D-11 | D | Atomically reserve disjoint quota slices, then reconcile actual usage | Deadlines alone allow double spending |
| D-12 | D | Five-second maximum local permit, renew with jitter | High production load; not claimed optimal |
| D-13 | U | VOD/live; follow host position; content changes allowed | Guests cannot choose independent timeline |
| D-14 | U | Chat mandatory; delete at room expiry | Reactions-only MVP rejected |
| D-15 | D | Basic auth/input/rate safety mandatory; advanced moderation excluded | Reporting/blocking remain recommendations |
| D-16 | U | Quiet Premium banner | Earlier no-prompt statement refined by owner |
| D-17 | U | 30d identifiable analytics retention | Aggregate-only longer retention needs anonymization |
| D-18 | U | Keep high-scale target: 10M rooms, 1B connections | Local proof cannot establish production capacity |
| D-19 | D | 10M creation attempts over 60s + 2x stress | Arrival window assumed; not physically simultaneous writes |
| D-20 | U | Local TypeScript web app, seeded sandbox | Hosted/real integrations not selected |
| D-21 | U | PostgreSQL/Redis via Docker; user installs Docker | Node-only SQLite alternative not selected |
| D-22 | D | Canonical state on server, host has control authority | Untrusted client clock/storage not authoritative |
| D-23 | D | Regional party consensus; account-partitioned quota/eligibility | Global consensus on every command rejected |
| D-24 | D | No server-wide rollback when advancing demo time | Reset seeded scenario for past-boundary cases |
| D-25 | D | Roster frozen, token may be reissued for same invitation | Dynamic replacement requires later policy |
| D-26 | D | Guest quota exhaustion preserves admission/chat | Stops sponsored playback only |
| D-27 | D | Premium guests bypass quota; upgrade changes future permits, keeps old usage | Downgrade still sees old usage in current window |
| D-28 | D | Host entitlement loss pauses sponsored playback until restored/expired | Room not silently reassigned |
| D-29 | D | Verified email canonicalization: trim + case-fold; no dot/+ alias rewriting | Alias-equivalence provider rules excluded |
| D-30 | D | No quota charge by playback speed; actual viewing seconds count | Seeking cannot create/free quota |
| D-31 | D | Unique per-invite opaque token + verified-email match | Shared room token insufficiently identity-specific |
| D-32 | D | Retention separates operational quota intervals from broad analytics, both max 30d identifiable | No permanent per-user aggregate history |
| D-33 | D | Host absence detected by 5s authority lease; no play without valid lease | Perfect instantaneous failure detection impossible |
| D-34 | D | 99% drift <=2s among ready, playing, adequately connected guests | Startup/autoplay failures measured separately |
| D-35 | D | Local report uses +1s playback deadline tolerance | Not a security guarantee against modified clients |
| D-36 | D | Email changes, account merges, and family profiles outside v1; invitations bind account after claim | Production integration must define these |
| D-37 | D | Local controls loopback-only and explicit demo mode | Never enabled on public production ingress |
| D-38 | D | Document visible conversation separately; no claim of official export | Hidden prompts/reasoning excluded |
| D-39 | D | All current viewers receive versioned party.authority snapshots on host renewal, including unchanged playback sequence | Private host ack/transport ping never refreshes guest authority |
| D-40 | D | Host renewals repeat readiness and playback intent; stalled reports commit PAUSED before renewal, READY requires explicit PLAY | Fixes lost buffering-PAUSE fallback without waiting for a healthy socket to expire |
| D-41 | D | One validated viewing-interval pipeline for Premium hosts/guests and sponsored viewers; only sponsored subset charged | Quota settlement alone cannot measure all viewing or group overlap |
| D-42 | D | Immutable content/revision/billing segment on measurement session and reservation; clip late reports at cutover | Current party content cannot determine a historical report's title |
| D-43 | U | Approved Go implementation: one gateway, one transactional core and one worker; React/Vite frontend; PostgreSQL, Redis, Kafka, ClickHouse and Mailpit in Compose | Supersedes the earlier Node/Fastify one-backend default; no replicas, Kubernetes or automatic scaling |

## Source corrections to carry forward

- An early answer assumed open enrollment until 100 accounts had joined. The owner replaced that with a preselected private roster.
- An early answer charged concurrent devices in the same party. The owner disallowed that; different parties can still consume concurrently.
- An early question recommended a global single active session. The owner explicitly allowed simultaneous parties.
- An early quota proposal used `active session count × elapsed time`. This is only correct if every active session is actually playing; intervals and reservations are the final design.
- An early answer suggested absolute aggregate 30s overrun. This is not supported solely by browser leases; final docs qualify enforcement and aggregate limits.
- A proposed reactions-only MVP/reporting expansion was not accepted. Mandatory chat remains; advanced moderation does not silently enter scope.

## Future support and delivery clarification

The owner requested an easily addable future customer-care restoration path after confirmed failed/no-watch attempts, with diagnostic evidence and a possible one-hour eligibility threshold. Preserve correlated measurements, reconciled reservation state and auditable account-adjustment boundaries; no customer-care implementation or active cooldown exception is added now. Distinguish creator creation-credit from sponsored guest usage correction. The one-hour policy's exact meaning is intentionally deferred until that feature is implemented. See [flow clarifications](27-flow-clarifications-and-support-extensibility.md).

Queue-based email/in-app delivery complements the existing outbox. Persist roster authorization before personal-chat links are usable; asynchronous delivery workers do not create membership or mark usedAt. The local Mailpit choice remains unchanged.

## External integration constraints

| Constraint | Local default | Production resolution |
|---|---|---|
| Docker not installed | User installs Docker Desktop/Compose before coding verification | Record exact supported install/engine versions |
| No production budget/provider | Local Compose; no paid services | Provisioning, ownership, cost ceiling, region selection |
| No commercial media credentials | Generated/sample licensed media and simulated HLS | Rights, geo restrictions, DRM/license enforcement |
| No real identity/email/billing | Mailpit and synthetic purchase adapter | Verified provider integration and webhook auth |
| No network/device support matrix | Current Chrome/Edge desktop + 100ms controlled latency profile | Measured regional/client support envelope |
| No billion-session test environment | Scripts and arithmetic, honestly labeled | Distributed load generators and dependency capacity |
| Production privacy policy not supplied | 30d event TTL, no personal data fixtures | Consent, legal basis, backup/erasure guarantees |

No additional product input is required to write this package or implement the seeded local demo. Ask only when replacing an explicit decision or expanding deployment authority.
