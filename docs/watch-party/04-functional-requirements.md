# Functional requirements

Every requirement is normative unless explicitly marked a recommendation. Test references link by ID to [the case catalog](17-test-catalog-and-traceability.md); implementation ownership is in [the task plan](18-implementation-plan.md). All writes are authenticated, validated, and idempotent where identified. Server time decides boundaries.

## Identity and invitations

| ID | Requirement and acceptance criterion | Verification |
|---|---|---|
| FR-ID-001 | Signed-out visitors authenticate before private admission. Return to the intended invitation after verification without exposing title/roster beforehand. | TC-ID-001 |
| FR-ID-002 | Email verification proves control of canonical invited address. Codes single-use, 10m lifetime, max five attempts, resend <=1/min and <=5/hour/address in sandbox. | TC-ID-002 |
| FR-ID-003 | Wrong verified email cannot claim a forwarded invite; generic failure does not expose invitation existence to outsiders. | TC-ID-003 |
| FR-ID-004 | Server session cookie is HTTP-only, SameSite=Lax, scoped to local app; production Secure required. Client-supplied identity is never trusted. | TC-ID-004 |
| FR-INV-001 | Creator submits 1–99 unique canonical guest emails; creator's own email and duplicates rejected. A 100-guest list is rejected before writes. | TC-INV-001 |
| FR-INV-002 | Invitation has opaque 256-bit token, stored as hash, bound to party+identity; expires no later than party. Raw token omitted from logs. | TC-INV-002 |
| FR-INV-003 | Verified account claims its invitation once; same account can rejoin, different account cannot steal claim. Claim and membership are transactional. | TC-INV-003 |
| FR-INV-004 | Roster is fixed at creation. Reissuing an invite rotates token for same identity, does not extend expiry or add capacity. | TC-INV-004 |
| FR-INV-005 | Email delivery asynchronous; failure/retry cannot duplicate room/roster or change eligibility. Local delivery only to Mailpit. | TC-INV-005 |

## Creation, lifetime, and privacy

| ID | Requirement and acceptance criterion | Verification |
|---|---|---|
| FR-PAR-001 | Only currently Premium accounts create; ownership fixed. Return denied without partial party/cooldown writes. | TC-PAR-001 |
| FR-PAR-002 | Create atomically reserves creator eligibility and roster; retries with same key/body return same result, changed body conflicts. | TC-PAR-002 |
| FR-PAR-003 | Reject another creation while unreleased cooldown exists; exactly at `createdAt+7d`, allow. | TC-PAR-003 |
| FR-PAR-004 | Expiry exactly `createdAt+24h`; all APIs, sockets, leases, and permits bounded by it. Worker delay grants no access. | TC-PAR-004 |
| FR-PAR-005 | First guest admission permanently sets `usedAt`; host self-entry does not. Playback failure does not undo used status. | TC-PAR-005 |
| FR-PAR-006 | Unused cleanup cancels room and releases eligibility in one transaction; used cleanup ends room without release. | TC-PAR-006 |
| FR-PAR-007 | First admission versus cleanup is serialized: one succeeds; never a live used room plus released restriction. | TC-PAR-007 |
| FR-PAR-008 | Only creator/invitees access room metadata after identity verification. No public search/list endpoints or link previews with private information. | TC-PAR-008 |
| FR-PAR-009 | Host can end room; all guests stop and leave active state. Terminal rooms cannot reopen; cooldown remains per used rule. | TC-PAR-009 |

## Admission and devices

| ID | Requirement and acceptance criterion | Verification |
|---|---|---|
| FR-DEV-001 | Admission admits only creator or matching claimed invitee; count never exceeds 100 total. Leaving/rejoining does not change roster capacity. | TC-DEV-001 |
| FR-DEV-002 | One active device lease for `(party, account)`. Second device sees transfer option rather than silently taking authority. | TC-DEV-002 |
| FR-DEV-003 | Explicit transfer fences old device atomically; stale connection cannot play/send party commands. | TC-DEV-003 |
| FR-DEV-004 | Same account can be active in different rooms on different devices; room state stays isolated, quota is shared. | TC-DEV-004 |
| FR-DEV-005 | Reconnect requires auth/lease revalidation and current snapshot. Socket reconnect alone does not take over a replaced device. | TC-DEV-005 |

## Host and playback

| ID | Requirement and acceptance criterion | Verification |
|---|---|---|
| FR-HOST-001 | Only creator's current host lease submits controls; server validates epoch and assigns order/timestamps. | TC-HOST-001 |
| FR-HOST-002 | Silent host loss invalidates authority <=5s after last renewal in demo; guests pause at authority deadline even if no disconnect event arrives. | TC-HOST-002 |
| FR-HOST-003 | Creator takeover increments epoch and pauses timeline; old device commands rejected; resume requires current host command. | TC-HOST-003 |
| FR-HOST-004 | Premium loss pauses sponsorship. Restore entitlement and host lease before play; retain original room expiry. | TC-HOST-004 |
| FR-HOST-005 | Each valid host renewal publishes party.authority with independent authorityVersion and complete current state/deadline to every current viewer; same-sequence renewals keep healthy Premium and sponsored guests playing. | TC-HOST-005, TC-PLAY-007 |
| FR-HOST-006 | Host renewals repeat latest monotone readiness/intent. BUFFERING/LOADING/ERROR or PAUSED intent atomically pauses before renewal; READY does not auto-resume. Lost immediate PAUSE is repaired by renewal, or lease expiry if renewals also fail. | TC-HOST-006 |
| FR-PLAY-001 | Host play/pause/seek/content changes update canonical state; guests cannot override it. | TC-PLAY-001 |
| FR-PLAY-002 | Late join receives content revision, epoch, sequence, anchor and current target position; autoplay-denied guest sees action. | TC-PLAY-002 |
| FR-PLAY-003 | Reject stale epochs/sequences; gap/reconnect resolves by snapshot, not unbounded replay. | TC-PLAY-003 |
| FR-PLAY-004 | Drift correction: <=250ms no action; 250ms–2s temporary 0.95–1.05 rate; >2s seek. No quota charge for seek distance. | TC-PLAY-004 |
| FR-PLAY-005 | Buffering pauses only affected guest; when ready it catches host. Host buffering pauses shared timeline through server state. | TC-PLAY-005 |
| FR-PLAY-006 | Live follows host's common program timestamp, including delayed playback; outside-DVR positions show resync state and valid target. | TC-LIVE-001 |
| FR-PLAY-007 | Live discontinuities/restarts increment content revision or reload mapping; clients cannot seek using unrelated sequence numbers. | TC-LIVE-002 |
| FR-PLAY-008 | Content end pauses room without ending party or cooldown; another eligible title can start. | TC-PLAY-006 |

## Sponsored allowance

| ID | Requirement and acceptance criterion | Verification |
|---|---|---|
| FR-Q-001 | Account budget 86,400 seconds in rolling 2,592,000-second window. Sum overlap of confirmed intervals across parties. | TC-Q-001 |
| FR-Q-002 | Concurrent playback adds: two 60m streams consume 120m, not 60m. Pause/buffer excludes confirmed duration. | TC-Q-002 |
| FR-Q-003 | Atomically reserve non-overlapping budget slices across sessions; consumed+outstanding <= current allowance. Duplicate request not charged again. | TC-Q-003 |
| FR-Q-004 | Permit <=5 content-playback seconds, capped by remaining allowance, room expiry, and host authority. No permit from unavailable quota authority. | TC-Q-004 |
| FR-Q-005 | Expired/lost permits stop playback; intervals are idempotently settled. Do not refund expired uncertain reservations before authorized time can no longer be consumed. | TC-Q-005 |
| FR-Q-006 | Exhaustion stops sponsored playback in all account sessions; keep chat/room admission and unobtrusive banner. In-flight valid reservations drain without new overspend. | TC-Q-006 |
| FR-Q-007 | Old usage restores allowance continuously as intervals exit window; no calendar reset. Delayed reports cannot insert consumption outside valid reservation bounds. | TC-Q-007 |
| FR-Q-008 | Upgrade affects future permits; existing intervals remain for 30d window. Premium playback does not debit sponsored allowance. | TC-Q-008 |
| FR-Q-009 | Server time and fenced session identity decide charge; client timestamps/seek position cannot mint allowance. | TC-Q-009 |

## Social, conversion, retention, operator

| ID | Requirement and acceptance criterion | Verification |
|---|---|---|
| FR-SOC-001 | Authenticated current members send room-isolated text <=2,000 Unicode code points; escape text, never execute markup. | TC-SOC-001 |
| FR-SOC-002 | Chat <=5 accepted messages/10s/account/party; retries dedupe by client ID; clear rate-limit feedback. | TC-SOC-002 |
| FR-SOC-003 | Emoji from fixed allowlist; cap 10 reactions/10s/account/party, coalesce/drop on overload. | TC-SOC-003 |
| FR-SOC-004 | Chat history visible only to admitted members while active; expired rooms expose none and delete content promptly. | TC-SOC-004 |
| FR-CONV-001 | Non-Premium guest sees quiet top banner; purchase simulation emits labeled sandbox event and entitlement update. No real charge. | TC-CONV-001 |
| FR-OBS-001 | Durable core lifecycle/usage/conversion events deduped into analytics; analytics outage cannot block ongoing playback. | TC-OBS-001 |
| FR-OBS-002 | Every viewer, including Premium host/guest, generates validated duration and title/group-overlap metrics; Premium debits zero quota. Single canonical open segment per party/account and common ingestion prevent duplicate measurement across request keys/adapters. | TC-OBS-002, TC-OBS-003, TC-OBS-006, TC-Q-010 |
| FR-OBS-003 | Session/reservation title, revision and billing class are immutable. Late pre-cutover reports retain original attribution; title/entitlement/device change opens a new segment, preventing overlap or reassignment to current title/class. | TC-OBS-004, TC-OBS-005 |
| FR-RET-001 | Identifiable analytics/event records erased <=30d after collection; intervals removed once outside quota window; logs/caches included. | TC-RET-001 |
| FR-RET-002 | Room chat unreadable at expiration; deletion worker retries; no long-lived chat-content backups in demo. | TC-RET-002 |
| FR-DEMO-001 | Deterministic sandbox seeds, reset, domain clock, fault controls and visible authoritative state. Loopback-only. | TC-DEMO-001 |

## Ownership, interface, and implementation traceability

The rows above give per-rule success/failure acceptance and test IDs. This table supplies shared actors, preconditions, authoritative state, public interfaces, and task ownership for each group. All routes are specified in document 10; all tasks in document 18.

| Requirement group | Actor / precondition | Authority | Interfaces / events | Tasks |
|---|---|---|---|---|
| FR-ID-001–004 | Visitor proves email; protected routes need session | Identity/challenge/session rows | auth start/verify/me/logout | 1–3 |
| FR-INV-001–005 | Creator Premium; claimant matching verified email | Party roster + claim transaction; private notification delivery | create, redeem, reissue; invite queued/delivered | 2–4 |
| FR-PAR-001–009 | Creator mutation or admitted guest; room active for nonterminal actions | Creator guard + locked party | create/get/cancel/end/admissions; party used/ended/expired | 2–4, 10 |
| FR-DEV-001–005 | Verified member; expected device epoch | Party/account device lease + connection generation | admissions/transfer/leave/lease renew; device replaced | 4–5 |
| FR-HOST-001–006 | Creator Premium, current lease and latest media report | Host epoch, authorityVersion, readiness, entitlement, canonical snapshot | lease renew/host.media/party.authority, playback command, host unavailable/transferred | 5–6 |
| FR-PLAY-001–008 | Media-ready member, valid authority and quota | Timeline anchor/revision; common live timestamps | snapshots/controls; media-ready player reports | 5–7 |
| FR-Q-001–009 | Non-Premium playback session; valid device/host/room | Account lock, interval ledger, reservations | quota/permits/settle; quota updated/exhausted | 2, 8 |
| FR-SOC-001–004 | Current admitted device; active room | Chat persistence/dedupe, rate limiter | chat history/send; reaction batch | 9–10 |
| FR-CONV-001 | Non-Premium guest, sandbox purchase only | Entitlement version, demo purchase record | banner events, demo purchase | 9–10 |
| FR-OBS-001 | Durable accepted domain mutation | Transactional outbox and consumer dedupe | domain events, dashboard queries | 10 |
| FR-OBS-002–003 | Every current viewer with server-bound session | Immutable measurement sessions, common interval ledger and sponsored-only charge | playback sessions/interval ingestion; canonical interval events | 6, 8, 10 |
| FR-RET-001–002 | Record past applicable retention cutoff | Request expiry filter + retention workers | expiry/retention completed/failed | 10 |
| FR-DEMO-001 | Local operator credential + demo mode | Scenario/clock/fault adapters | operator state/scenario/fault routes | 11–12 |

## Failure and admission behavior

Guest presence is distinct from playback eligibility. A guest may be admitted while host absent/quota exhausted and sees a paused state. No unknown account sees private metadata. Denied admission creates neither membership nor used status. An admitted member can remain in room during temporary service failure, but expired authority/permits stop media.
