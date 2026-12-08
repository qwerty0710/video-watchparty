# Audit findings and corrections

The audit used Superpowers review/design guidance and the visible discussion. Findings are design analysis, not a review of existing application code.

| ID | Severity | Finding / evidence | Final disposition and verification |
|---|---|---|---|
| A-01 | Critical | “At same time” lacks arrival window; concurrency does not imply request rate | Default 60s arrival and independent load profiles; document assumption in capacity tests |
| A-02 | Critical | 10M ×100 =1B connections was initially an unconfirmed ceiling | User retained it; production target, not local measured result |
| A-03 | Critical | 99 invites ×10M =990M identities; sync notifications overwhelm create | Batched authoritative roster + asynchronous notifications; TC-INV-005 |
| A-04 | Critical | Host client clock/state cannot be trusted canonical storage | Host input validated by server epochs/timestamps; TC-HOST-001/003 |
| A-05 | High | Global linearizability for every playback event harms latency/availability | Per-party regional authority; only account rules cross parties; NFR-C-* |
| A-06 | High | Short permits amplify quota writes: 1B/15s=66.7M/s | Local 5s permits explicit cost 200M/s worst case; production optimization qualified |
| A-07 | Critical | Deadline-only active-session formula can double spend concurrent remaining allowance | Atomically disjoint reservations + interval settlement; TC-Q-003/005 |
| A-08 | High | Popular-title launch overloads auth/DRM/CDN/analytics, not just room database | Dependency load profiles and salted analytics keys |
| A-09 | High | “Any content” now needs future policy hook and existing rights constraints | Policy adapter permissive for sandbox; no invented sponsorship rights |
| A-10 | High | Anonymous invite entry conflicts with private fixed roster without identity matching | Verified email + bound token/account; TC-ID-003 |
| A-11 | Medium | 99.995% allows ~2.16m/month; 2m recovery nearly uses budget | Core target 99.99%, region-level SLIs and honest RPO |
| A-12 | Medium | Chat deletion/moderation policy unclear | Mandatory chat; auth/input/rate protections; advanced moderation deferred |
| A-13 | Medium | 30d post-exposure purchase is association, not causal lift | Report attributed conversion and randomized experiment separately |
| A-14 | Medium | IDs in metric labels create unbounded cardinality | IDs only controlled sampled logs/traces; bounded metric labels |
| A-15 | High | Cooldown from usedAt conflicted with creation anchor | User: creation anchor; unused cleanup exception; TC-PAR-003/006/007 |
| A-16 | High | Global one-device ban contradicted concurrent-party behavior | User permits multiple parties; per-party lease + account quota; TC-DEV-004 |
| A-17 | High | 30s aggregate overrun claim unsupported by browser-only timers | No invented absolute anti-tamper guarantee; permits reserve budget, media integration required |
| A-18 | High | TTL cleanup alone can expose expired rooms/chat | Authorize on expiresAt; logical invisibility independent of worker; TC-PAR-004 |
| A-19 | Medium | Late conversion events and 30d retention conflict with indefinite user-level attribution | Fresh bounded exposure records, anonymize/drop old linkage, publish attribution loss |
| A-20 | Medium | README could imply application already exists | Status/evidence explicitly docs only; planned commands labeled |
| A-21 | High | Live media sequence indices differ across playlists/clients | Common program timestamps + DVR clipping; TC-LIVE-001/002 |
| A-22 | High | Guest join versus unused cancellation could release used cooldown | Transactional lock ordering and loser rejection; TC-PAR-007 |
| A-23 | Medium | Demo time acceleration can corrupt playback/lease timers | Separate monotonic lease/media time and adjustable domain clock; TC-DEMO-001 |
| A-24 | High | Refund on socket close permits late old-device usage | Fenced session + safe reservation expiry before reclaim; TC-Q-005 |
| A-25 | High | Host renewals had no specified freshness path to guests; unchanged command sequence could cause five-second false pause | Independent authorityVersion + room-wide party.authority; TC-HOST-005/TC-PLAY-007 |
| A-26 | Medium | Lost buffering PAUSE was incorrectly bounded by lease expiry while a healthy socket kept renewing | Latest readiness/intent repeated in every renewal, atomic pause, explicit resume; TC-HOST-006 |
| A-27 | Medium | Quota-only interval producer omitted Premium host/guest watch time and actual group overlap | Universal validated measurement, sponsored-only charge; TC-OBS-002/003, TC-Q-010 |
| A-28 | Medium | Reservation revision lacked durable original title binding after content switch | Immutable playback-session and reservation contentId/class; late report clipped at cutover; TC-OBS-004/005 |

## Rejected/superseded approaches

- Public room link with first-100 enrollment: user replaced with preselected invitees.
- 100 guests plus host: user chose 100 including host.
- One allowance per party/device: user chose account-wide rolling allowance.
- Calendar week or calendar month resets: rolling elapsed windows chosen.
- Global one active party per account: explicitly rejected.
- Reactions-only MVP: chat mandatory.
- Requiring purchase prompts to proceed: no forced upsell.
- SQLite fallback: user selected Docker installation for PostgreSQL/Redis.
- Production microservice fleet in local demo: unnecessary; preserve boundaries without operational overhead.
- Whole conversation as normative specification: superseded ideas remain historical only.

## Residual risks

Production media authorization, subscription revocation latency, geo licensing, browser suspension, email alias/merge policy, and regional quota failover require real integrations and infrastructure tests. The demo explains these gaps. No documentation audit can establish billion-session feasibility or eliminate all possible corner cases.
