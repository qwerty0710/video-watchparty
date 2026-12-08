> Current implementation: Go gateway/core/worker, one instance each, Compose dependencies and Shaka browser player. Use [the current runbook](19-local-setup-and-runbook.md) and [verification status](22-handoff-status-and-verification.md) before this acceptance walkthrough. This script is a rehearsal target; unexecuted browser/media/load cases must be identified as pending, never narrated as a successful demonstration. Kafka is an asynchronous delivery boundary and does not grant room access.
# Interview demonstration script

**Goal:** explain the product and demonstrate privacy, synchronized VOD/live, host fencing, cross-party quota, chat, metrics, and failure behavior in 12–15 minutes. Do not claim production capacity from the laptop.

## Preparation (before the call)

- Complete [setup](19-local-setup-and-runbook.md); run actual unit/integration/browser tests.
- Prepare local media; verify live HLS already has >=30s DVR history.
- Reset `clean-start` (accounts/catalog, no room or cooldown); leave operator/dashboard visible. `welcome` is an already-created room fixture for tests and must not be used before demonstrating a new creation.
- Use separate browser profiles/Playwright contexts, not ordinary tabs sharing one cookie jar: hostA, hostA transfer device, guestA, outsider. Add hostB/second guest context only for concurrent scenario.
- Set readable zoom and arrangement: host+guest side by side, operator in a third window. Minimize code/terminal clutter.
- Open Mailpit; display only synthetic addresses. Disable real notifications.
- Keep test summary and a sanitized short screen recording as fallback evidence, clearly labeled recorded.
- Ensure no active failpoints. Display SANDBOX/run ID. Do not rely on external streaming URLs or paid providers.

## Full walkthrough

| Time | Action | Expected evidence / narration |
|---|---|---|
| 0:00–1:00 | Describe original intent and three authority boundaries | “A Premium host brings invited friends. Rooms are independent; accounts share quota. Privacy and budget use strong consistency.” |
| 1:00–2:30 | hostA creates room with synthetic guest emails; open invitation and verification code in Mailpit | Expiry at created+24h, roster cap, cookie established, usedAt after first admitted guest |
| 2:30–3:15 | outsider opens copied guest link while authenticated as wrong email | Generic denial, no title/roster, no membership; verified identity matters more than possession of link |
| 3:15–4:45 | Host plays/seeks VOD; guest joins late or reloads | Actual video positions converge; snapshot sequence and drift visible; guest cannot seek independently |
| Within existing playback segment | Briefly show authorityVersion advancing without a new command; point to automated60s evidence | Premium and sponsored guests receive renewed deadlines; playback sequence can remain unchanged |
| 4:45–6:15 | Drop host renewal; wait; transfer to creator's second device | Guest pauses by authority deadline; epoch increments; old-host command rejected; explicit resume |
| 6:15–8:15 | Load concurrent scenario, guestA joins A+B, seed10s remaining while paused, play both | Separate timelines; two reservations share one budget; additive use drains in ~5s if both ready; no overspend; chat still works |
| 8:15–9:00 | Banner synthetic purchase | Unobtrusive banner, labeled fake purchase; future Premium playback allowed; historical usage remains |
| 9:00–10:30 | Live scenario, host20s behind edge; late guest joins | Same program timestamp, not independent live edge; show DVR bounds |
| 10:30–11:30 | Expiry scenario; advance10s; run retention | Expired access immediately denied; history hidden; physical chat rows deleted after worker |
| 11:30–12:30 | Rolling quota fixture; advance30s and30s | Old contribution60→30→0s, continuous restoration; no monthly reset |
| 12:30–13:30 | Pause/resume analytics worker; show event dedupe or saved automated result | Domain continues, backlog recovers; one purchase/usage effect |
| 13:30–15:00 | Show test report and capacity arithmetic | One billion is design target; quota renewal/DRM/CDN load and regional consensus remain production validation |

Scenario switching resets demo state and pauses sessions. Announce it rather than pretending all examples occur in a single uninterrupted room. If time is limited, rolling restoration and outbox recovery can use automated evidence rather than extra live windows.

## Five-minute version

1. 0:00–0:40: product intent and private roster.
2. 0:40–1:30: verified guest joins actual VOD; forwarded invite denied.
3. 1:30–2:30: host drop/takeover, pause and old epoch rejection.
4. 2:30–3:30: two rooms consume shared near-zero allowance; chat survives exhaustion.
5. 3:30–4:15: live follow and domain-time expiry using preset fixture.
6. 4:15–5:00: metrics/test report, consistency/availability/capacity explanation.

## Exact checkpoints to show

- Roster size includes host; not public first-come admission.
- `createdAt`, `expiresAt`, `usedAt`, `blockedUntil` have different meanings.
- Old device socket existing does not mean old device owns authority.
- Quota `confirmed`, `reserved`, `uncertain`, `available` are distinct.
- Two party positions can differ for one guest, but its quota cannot split into independent balances.
- Host seek moves the shared VOD/live-DVR target; only actual playback seconds count. A pre-seek report cannot overwrite the newer sequence.
- Premium host/guest watch time is present in the same validated ledger, with zero sponsored charge. Late reports retain original title/class.
- Chat survives quota exhaustion but not party expiry.
- Dashboards exclude sandbox events from production business reporting.
- A clock-advance demo tests logic, not a 24h connection soak.

## Likely questions and concise answers

**Why not globally strong consistency everywhere?** Account quota crosses rooms; party timeline only needs one ordered regional owner. Global consensus per command would add latency and reduce availability for unrelated rooms.

**What if host and guests partition?** Bounded host/device/permit authority expires; guests pause. There is no guest-host election or stale-client fail-open mode.

**Can two concurrent rooms overspend?** Disjoint account reservations serialize grants; notifications do not enforce the invariant. Lost acknowledgements retry same key.

**Is the host the source of truth?** Host chooses controls; server validates current host epoch and stores canonical order/time. Untrusted client clocks do not own state.

**Why a reservation ledger?** Starts/stops can race and reports can be delayed. A mutable “remaining” counter plus client deadlines can double spend or double charge.

**How do guests know the host is still present without commands?** Each accepted renewal carries readiness/intent and produces a full party.authority snapshot with independent authorityVersion. Guests refresh from newer versions even with unchanged playback sequence. Mere socket liveness cannot extend authority or keep a stalled host PLAYING.

**What happens if the host's buffering PAUSE is lost?** Every renewal repeats the latest readiness and intent. The server pauses before extending authority; if all renewals are also lost, the old deadline expires. Ready recovery requires explicit PLAY.

**How are Premium viewing and content switches measured?** All viewers submit validated intervals; only sponsored intervals debit quota. Sessions retain immutable title/revision/class, so a delayed A report remains A after B begins. Show automated mixed/Premium and late-settlement cases rather than inventing a live result.

**Why five-second permits?** Easy to demonstrate bounded cooperative stopping. At extreme production load it is expensive; document longer/batched reservations and media enforcement tradeoffs rather than calling this production-optimal.

**Does this stop a malicious viewer copying media?** No. Sample media is not DRM. Production must bind media authorization/licenses and buffered access to session/entitlement policy.

**How do you measure conversion?** Attribute purchases within declared windows, dedupe, and distinguish that association from causal lift measured by controlled eligibility cohorts.

**How do you achieve a billion viewers?** Partition authority by account/party, distribute edge connections, keep media on CDN, isolate cells, and validate each dependency on provisioned infrastructure. This laptop does not prove the target.

**What about popular content?** Catalog policy hook can exclude sponsored access later; local samples are permissive. Existing licensing/geo restrictions still apply in production.

## Failure fallback

- Autoplay denied: show intended Start playback control and resync.
- Live feed fails: show manifest/program timestamp and stored passing live test; continue VOD.
- Docker/backend fails: use sanitized recording/report, explicitly state it is recorded evidence.
- Demo state polluted: reset named scenario, explain reset, do not manually edit database during presentation.
- Tests have failures: disclose them and demonstrate unaffected paths; never display fabricated green output.

## Rehearsal acceptance

Two fresh resets produce the same visible behavior; required flows fit in15m; text is readable over screen share; no personal data appears; owner can explain each pause reason and production limitation without reading raw code. Record actual rehearsal duration and browser versions in the evidence file.
