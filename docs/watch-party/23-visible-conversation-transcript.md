# Visible conversation record

## Provenance and limits

This is a manually transcribed record of the user-facing discussion available to the preparing agent. It is not an official platform export. Main user/assistant text is preserved below; structured question answers are explicitly labeled. Tool internals, system/developer instructions, hidden reasoning, and non-user-facing execution output are excluded. Progress commentary is collected separately at the end. The record stops at the documentation-writing turn; its final delivery message cannot be included before it exists.

Historical assistant answers include mistakes, recommendations, assumptions, and superseded proposals. Use [confirmed scope](02-confirmed-scope-and-glossary.md) and [decisions](03-decisions-assumptions-and-open-constraints.md) for implementation. The opening request's original spelling is preserved.

## 1 — User: original feature

Im designing a feature for a video streaming platform which is only availble for premium users.

# **Watch Party Feature**

One of the features that can significantly improve user engagement is a synchronized social viewing experience — allowing multiple users to watch the same content together while interacting in real time.

As part of the engagement platform, we want to build a new feature called **“Watch Party”** — which allows users to create a shared viewing room where friends/invitees can watch and react to content together.
Design the Watch Party system such that:

* Users can create a watch party and invite other users to join
* Multiple participants can watch the same content in a synchronized manner
* Users can interact via reactions, emojis, chat messages, or lightweight social interactions during playback
* Support both VOD and live-streamed content
* Handle users joining late into an ongoing session
* Allow users to share watch party invites through links
* Measure the success of the feature by tracking metrics
* The watch party experience should remain consistent across multiple devices that the user is logged into

- The scope of the design is to make a user with premium enable the user without premium to be able to view the content with a cap in the view time.

## 2 — User: clarify first

Ask me any questions that you might have before we dive into functional requirements

## 3 — Assistant: initial questions

Before defining functional requirements, I’d like to settle these product and policy questions. The first six are the most important:

1. **Guest eligibility:** Must non-premium guests be signed-in users, or should anonymous invitees also be allowed?

2. **Viewing cap:** How should the free viewing limit work?

   - Fixed minutes per watch party
   - Minutes per guest per day
   - Minutes per title
   - A monthly sponsored-viewing allowance

   My starting recommendation is a per-user, per-title allowance that cannot be reset by rejoining or switching devices.

3. **Cap expiration:** When a guest reaches the limit, should playback stop immediately, let them finish the episode, or allow them to remain in chat while showing an upgrade prompt?

4. **Premium sponsorship:** Does only the creator need Premium, or must a Premium user remain in the room throughout playback? What happens if the host disconnects temporarily or leaves intentionally?

5. **Content eligibility:** Can Premium users sponsor access to every title, including sports and paid live events, or will licensing rules exclude some content?

6. **Room size:** What is the expected and maximum participant count—small friend groups such as 5–10 users, or larger creator-led rooms?

7. **Playback control:** Should only the host control play, pause, and seek, or can controls be shared? Can the host transfer control?

8. **Live content:** Should parties follow the true live edge, or may the host rewind and keep everyone at a delayed position?

9. **Invite behavior:** Should links be reusable or single-use? Should rooms support approval, passcodes, expiration, revocation, and removing participants?

10. **Cross-device policy:** If one account is logged into multiple devices, should only one device actively play in the party while the others mirror room state, or may all devices stream simultaneously?

11. **Account identity:** Is party membership tied to an account, an individual profile within an account, or a device session?

12. **Safety and moderation:** Are chat history, reporting, blocking, profanity filtering, parental controls, and age restrictions required for the first release?

13. **Platforms:** Which clients are in the initial scope—web, Android, iOS, connected TVs, or all of them? TVs may need a phone-based chat experience.

14. **Commercial goal:** Is the primary success measure Premium conversion, engagement/watch time, retention, or acquisition through invitations?

15. **Scale:** What launch traffic should we design for—expected concurrent rooms, participants per room, and major live-event peaks?

You can answer only the first six initially; the remaining questions can be resolved as we shape the requirements.

## 4 — User: first answers

1. The guests can be non signed in users but they have to signin to view the content
2. A watch party should last for 24 hours with a 100 users at max. A user can only create one party per week.
3. refer to 2
4. We are not prompting the users to purchase. We are focusing on collection of data. Focus on observability and metrics while designing.
5. Premium users should be present at all times and should be the source of truth for the video playback
6. refer 2
7. refer to 5
8. We are syncing to the host at all times
9. Invite should be valid for 24 hrs
10. Each device from guest can be counted as different but should be allowed to view but the hos can be host only from one account
11. refer to 10
12. this is for future not currently on the focus
13. The success goal is check the popularity of the content and users converted to premium. In future it would be the  case that the most popular content would not be allowed. The intention is to get the users who are interested in watching content as a group and interested in content of that sort and bring them to our platform
14. refer to 13
15. refer to 13

## 5 — Assistant: follow-up questions

Thanks—this establishes the core model: a Premium host sponsors a 24-hour, host-controlled room for up to 100 participants, while invitations bring signed-out visitors into the sign-in funnel.

Before functional requirements, I need to resolve these remaining ambiguities:

1. **Guest viewing-time cap:** Is 24 hours only the room lifetime, or also the maximum viewing allowance for each non-Premium guest? If there is a shorter cap, what is it?

2. **Cap identity:** Because each guest device is treated separately, does switching devices grant a fresh allowance, or should viewing time still be aggregated by signed-in account?

3. **Capacity:** Does the 100-user limit mean 100 signed-in accounts or 100 active device sessions? For example, does one guest using two devices consume two slots?

4. **Host presence:** How long should the room tolerate a host disconnect—such as 30–60 seconds—before pausing playback for everyone? Should the party terminate if the host does not return?

5. **Host device switching:** Can the Premium host hand off control from one device to another while retaining the same party, with only one active host device at a time?

6. **Weekly limit:** Does “one party per week” mean a rolling seven-day period or a calendar week? Does a cancelled or unused party count?

7. **Party start:** Does the 24-hour lifetime begin when the room is created, when the host first starts playback, or when the first guest joins?

8. **Content scope:** Is each party locked to one movie, episode, or live event, or can the host change content inside the same 24-hour room?

9. **Social MVP:** Which interactions are required initially—chat, emoji reactions, polls, or only reactions? Even if moderation is postponed, should chat be ephemeral and deleted when the party expires?

10. **Conversion attribution:** Since there is no purchase prompt, how should an eventual Premium conversion be attributed to Watch Party—for example, conversion within 7 or 30 days after joining?

11. **Data collection:** May we retain user-level party activity for personalization and conversion analysis, or should analytics use pseudonymous identifiers with a defined retention period?

My recommended defaults are: separate 24-hour room lifetime and guest viewing cap, account-level cap across devices, 100 concurrent devices, a 60-second host reconnection grace period, rolling seven-day creation limits, and a 30-day conversion-attribution window.

## 6 — User: partial answer before interrupted turn

1. yes room lifetime. a user once enrolled into the watch party is a user and the max of such is 100. no new accounts can view after that.
2. No the same limit since it is the same account
3. yes refer to 1

The turn was intentionally interrupted. No completed assistant answer is present for this partial message.

## 7 — User: complete replacement answers

1. yes room lifetime. a user once enrolled into the watch party is a user and the max of such is 100. no new accounts can view after that.
2. No the same limit since it is the same account
3. yes refer to 1
4. Host can be a host from only one device. If the host wants to swtch devices we can have a swicth option available from the other device. If the host disconnects we can make the new device form the host the host device and the video will be paused for all the guests in the mean time
5. Once a party is used (a guest joins) the party is marked as used. then the 7 day limit is in place. if a party was created in last 7 days we cannot create a new one. the limit can be removed for a new party if the user puchases something but for now it is not in the scope
6. rwfer 5
7. refer 5
8. any content can be played for now
9. yes discard the chat
10. we can have a banner in the top for the purchase for the guests at the top. nothing flashy
11. 30 day retention period for user identifyable data.

## 8 — Assistant: clarify cap

The model is now mostly clear. One critical point remains:

What is the actual playback-time cap for a non-Premium guest?

The room may exist for 24 hours, but the original scope says sponsored guests have a capped viewing time. For example, should each guest receive:

- 30 minutes per party
- 2 hours per party
- The full 24-hour party lifetime

The allowance will be tracked per signed-in account across all its devices. Switching devices will not reset it, and reaching 100 enrolled accounts permanently closes enrollment for that party even if someone leaves.

## 9 — User: rolling allowance

playback time for a guest should be capped for 24 hrs content for 30 days. window based rolling

## 10 — Assistant: functional requirements v1 (historical)

Understood. The entitlement rule is:

> A non-Premium account may consume up to 24 hours of Watch Party playback during any rolling 30-day window, shared across all devices and parties.

At time `T`:

```text
remaining allowance =
24 hours − eligible playback consumed between (T − 30 days) and T
```

Older usage continuously falls out of the window; there is no fixed monthly reset.

## Functional requirements v1

### 1. Party creation

- Only Premium accounts can create and host a party.
- An account cannot create a party if it created another party during the preceding rolling seven days.
- A party and its invite link expire 24 hours after creation.
- A party is marked `used` when its first guest enrolls.
- The room may play any available VOD or live content.
- Content may be changed during the room’s lifetime.

### 2. Invitation and enrollment

- Invite links may be shared outside the platform.
- A signed-out visitor must sign in or create an account before enrollment.
- Enrollment is tied to the signed-in account, not the device.
- A party can enroll at most 100 distinct guest accounts.
- Enrollment is permanent for capacity purposes. When 100 accounts have enrolled, no new accounts may join even if earlier guests leave.
- Previously enrolled guests may leave and rejoin until the party expires.
- Multiple devices belonging to one guest account share one enrollment slot and one playback allowance.

### 3. Guest playback allowance

- The 24-hour allowance applies only to non-Premium accounts.
- Consumption is aggregated across parties and devices.
- Only actual content playback counts; paused, buffering, advertisements, and disconnected time do not.
- Concurrent playback on two devices consumes two playback seconds per wall-clock second.
- Playback usage is measured server-side using validated player heartbeats.
- Before playback starts, the platform checks the account’s remaining allowance.
- When the allowance reaches zero:
  - Playback stops on all devices using that account.
  - The guest may remain in the party and use social features.
  - A restrained Premium banner remains available.
- If the guest becomes Premium, the sponsored-playback cap no longer applies.

### 4. Host authority

- A Premium host must remain present for guests to play content.
- Only one device may hold the host role at a time.
- The host device is the authoritative source for:
  - Selected content
  - Play and pause
  - Seek position
  - Live-stream position
  - Content changes
- Guests cannot independently control the shared playback timeline.

### 5. Host disconnection and device switching

- If the host device disconnects, playback pauses for every guest.
- The party remains available until its 24-hour expiration.
- Another device signed into the same host account can select **Switch host to this device**.
- The backend atomically transfers the host lease to that device.
- Playback remains paused during the transfer and resumes from the last authoritative position.
- Two devices must never hold the host lease simultaneously.

### 6. Playback synchronization

Each host update contains a monotonically increasing sequence number:

```text
partyId, contentId, playbackState, position,
liveOffset, playbackRate, sequenceNumber, serverTimestamp
```

- Late joiners receive the latest authoritative snapshot and begin at the host’s current position.
- VOD guests seek to the host position.
- Live guests synchronize to the host’s live offset, even when the host is behind the live edge.
- Clients periodically measure drift:
  - Small drift: temporary playback-rate adjustment
  - Large drift: seek to the authoritative position
- Stale or out-of-order host events are ignored.
- Host commands must be delivered over a real-time channel, with periodic snapshots as recovery.

### 7. Social interactions

- Guests and the host may send chat messages and emoji reactions.
- Messages are limited to the party and delivered in real time.
- Chat history is deleted when the party expires.
- Long-term chat storage, advanced moderation, reporting, and filtering are outside the current scope.
- Basic rate limits and payload validation are still required to prevent service abuse.

### 8. Premium banner and conversion

- Non-Premium guests see a small, persistent Premium banner at the top of the experience.
- The banner must not interrupt playback or cover player controls.
- Track banner impressions, clicks, checkout starts, and purchases.
- A Premium purchase is attributed to Watch Party if it occurs within 30 days of the user’s latest qualifying party interaction.

### 9. Required product metrics

The main funnel should be:

```text
Invite delivered
→ Invite opened
→ Sign-in started
→ Sign-in completed
→ Guest enrolled
→ Playback started
→ Meaningful watch time
→ Premium banner clicked
→ Premium purchased
```

Content-popularity metrics should include:

- Unique parties and hosts per title
- Enrolled guests per title
- Unique non-Premium viewers
- Guest playback hours
- Average party size
- Invite-to-enrollment rate
- Late-join rate
- Repeat party participation
- VOD completion rate
- Live-event watch duration
- Reactions and messages per viewing hour
- Premium conversion within 1, 7, and 30 days

### 10. Operational observability

Track and alert on:

- Join-to-playback latency
- Playback drift at p50, p95, and p99
- Host event delivery latency
- Host disconnect and recovery rate
- Host-device transfer failures
- Playback-heartbeat gaps
- Guest allowance calculation errors
- Unauthorized playback attempts
- WebSocket connection and reconnection failures
- Party creation and enrollment errors
- Player startup failures and buffering rate
- Concurrent rooms, viewers, and real-time connections
- Usage by title, device type, client version, and VOD versus live

### 11. Data retention

- User-identifiable event data is retained for 30 days.
- Identifiers should be pseudonymous wherever direct identity is unnecessary.
- After 30 days, identifiable records are deleted or irreversibly aggregated.
- Aggregated content and service-health metrics may be retained longer.
- Chat is deleted at party expiration rather than retained for 30 days.

One assumption in this version is that the 100-person capacity means **100 guest accounts plus the host**. Concurrent streams from the same guest account share one enrollment slot but consume allowance separately.

## 11 — User: private roster and one device

for the 100 person limit, the user is inviting them and the whole thing is private. so there is no chance a new person can join it other than the 100 pre selected members. The maximum devices is 1 for a user.

## 12 — Assistant: private room correction

Understood. This changes the party from open enrollment to a private, allowlisted room.

Updated requirements:

- The host selects the complete invitee roster when creating the party.
- The roster cannot exceed the party’s participant limit.
- Only the host and preselected invitees can discover or access the party.
- A forwarded invite link does not grant access to an account outside the roster.
- Invite links use opaque, expiring tokens and validate the signed-in account against the roster.
- Signed-out invitees are returned to the party after authentication.
- The host may remove invitees, but cannot replace them after the party begins unless explicitly supported later.
- Each account may have only one active device in the party.
- Opening the party on another device requires a device-transfer action and disconnects the previous device.
- The same single-device rule applies to the host, with playback paused during host-device transfer.
- Device switching does not reset the guest’s rolling 24-hour playback allowance.
- Party membership, chat, playback events, and metadata must never be exposed through public discovery or searchable endpoints.

I’ll treat the limit as **100 total people, including the host**, meaning up to 99 invited guests. If you intended 100 guests plus the host, that limit can simply be changed to 101 total participants.

## 13 — User: NFR and scale request

Now create the non functional requirements for this. 10M users who have premium can create parties at the same time. There will be traffic spikes at times when a popular video is published in the platform. Account for those too. Take the consistency and availaibility as the major consideration before doing this

## 14 — Assistant: initial NFR proposal (historical)

Below are measurable non-functional requirements, with consistency and availability treated as first-class concerns.

A key scaling interpretation: “10 million users create parties at the same time” must be expressed as an arrival window. I’ll use **10 million creation attempts within 60 seconds** as the peak target:

```text
Peak creation rate: 166,667 requests/second
Required 2× headroom: approximately 334,000 requests/second
Maximum theoretical participants:
10 million rooms × 100 participants = 1 billion active sessions
```

The media itself should continue to be delivered through the video CDN. The Watch Party platform handles only access control, synchronization, chat, reactions, and telemetry.

## 1. Consistency model

The system should not use the same consistency model for every feature.

| Data or operation | Required consistency | Partition behavior |
|---|---|---|
| Private invite roster | Strong/linearizable | Reject access if membership cannot be verified |
| Weekly creation limit | Strong/linearizable | Do not create until eligibility is confirmed |
| Party expiration | Strong | Expired parties cannot be revived by stale clients |
| Host-device lease | Strong, single writer | Pause the party if host ownership is uncertain |
| Guest-device lease | Strong | Only one device may remain active |
| Playback allowance | Strong account-level ledger | Stop when the current playback permit expires |
| Canonical playback state | Ordered per party | Pause or reload the latest snapshot on conflict |
| Content changes | Ordered per party | Ignore stale or out-of-order commands |
| Chat and reactions | Eventual | Temporary delay or loss is acceptable |
| Analytics | Eventual and durable | Buffer and process asynchronously |

### Split-brain prevention

- Every party has exactly one active host lease.
- The lease contains a monotonically increasing `hostEpoch`.
- Every playback event contains `hostEpoch` and `sequenceNumber`.
- Guests reject events from an older epoch or sequence.
- Host takeover uses an atomic compare-and-set operation.
- If lease ownership cannot be established, playback pauses rather than allowing two authoritative hosts.
- Client retries must use idempotency keys so they cannot create duplicate parties, invitations, messages, or usage records.

Consistency takes priority over playback availability when privacy, entitlement, device limits, or host authority are uncertain.

## 2. Availability objectives

| Capability | Monthly availability target |
|---|---:|
| Party creation | 99.99% |
| Invite authorization and joining | 99.99% |
| Host and guest device leasing | 99.995% |
| Playback synchronization | 99.99% |
| Playback allowance enforcement | 99.995% |
| Host-device transfer | 99.95% |
| Chat and reactions | 99.9% |
| Analytics ingestion | 99.9% |

Additional requirements:

- No single machine, availability zone, database node, gateway, or message broker may be a single point of failure.
- Critical services must operate across at least three availability zones.
- A single service or cell failure must not affect more than 1% of active parties.
- Existing parties should remain operational during a deployment.
- New party creation may be temporarily throttled to protect active playback sessions.
- Chat, reactions, and nonessential telemetry should be degraded before synchronization or authorization.

## 3. Regional failure and disaster recovery

- Parties should be assigned to a home region and processing cell.
- Party state must be synchronously replicated across availability zones within that region.
- Globally unique data—weekly creation eligibility, playback allowance, and device ownership—must use globally consistent storage or an equivalent ownership mechanism.
- Clients must reconnect automatically to a healthy gateway after failure.
- Regional recovery objectives:
  - Critical authorization and quota data: `RPO = 0`
  - Latest playback snapshot: `RPO ≤ 5 seconds`
  - Critical services: `RTO ≤ 2 minutes`
  - Chat and reactions may lose the most recent messages during a full regional failure.
- After failover, the party starts paused until the host lease is re-established.

## 4. Scale and elasticity

The system must support:

- 10 million creation attempts during a 60-second release spike.
- At least 334,000 creation requests per second during controlled load testing.
- 10 million simultaneously active party records.
- Up to 100 identity-bound participants per party.
- A theoretical upper bound of one billion concurrent participant sessions.
- Sudden concentration around one title without creating a hot database partition.
- Independent scaling of:
  - Creation and invitation services
  - Identity and authorization checks
  - Real-time connection gateways
  - Playback-state distribution
  - Chat and reactions
  - Usage metering
  - Analytics ingestion

Partitioning must use a well-distributed value such as `partyId`, not `contentId`. A popular title must not send all traffic to the same storage partition.

Infrastructure should pre-scale before scheduled premieres and support automatic scaling for unexpected releases.

## 5. Performance targets

Targets apply during normal operation and the defined peak load:

| Operation | p95 | p99 |
|---|---:|---:|
| Create party | 500 ms | 1 second |
| Open and validate invite | 500 ms | 1 second |
| Join an existing party | 1.5 seconds | 3 seconds |
| Acquire guest-device lease | 500 ms | 1 second |
| Transfer host device | 2 seconds | 5 seconds |
| Host command delivery | 250 ms | 750 ms |
| Late joiner synchronization | 2 seconds | 5 seconds |
| Chat or reaction delivery | 500 ms | 2 seconds |
| Playback allowance lookup | 200 ms | 500 ms |

Playback synchronization targets:

- At least 99% of active guests should remain within two seconds of the host.
- Drift above two seconds should trigger correction.
- A host disconnection should pause guests within ten seconds at p99.
- A guest reaching the allowance limit should stop within one playback-permit interval, with a recommended maximum overrun of 15 seconds.

## 6. Playback allowance correctness

- Usage must be maintained per account across devices and parties.
- Only one active party device is permitted for an account.
- Playback clients receive short-lived playback permits.
- Permits should not authorize more than 15 seconds beyond confirmed remaining allowance.
- Usage events must be idempotent and resistant to duplicate, delayed, and out-of-order delivery.
- Reconciliation must detect differences between issued permits and recorded playback.
- Allowance calculations must include all eligible playback during the preceding rolling 30 days.
- Quota enforcement cannot depend exclusively on client-provided timestamps.
- Clock calculations must use authoritative server time.

## 7. Graceful degradation and overload protection

During extreme traffic, services degrade in this order:

1. Sample noncritical analytics.
2. Reduce reaction frequency.
3. Delay chat delivery.
4. Temporarily disable chat and reactions.
5. Queue or throttle new party creation.
6. Preserve private-party authorization, device limits, playback quotas, and host synchronization.

The system must never improve availability by:

- Allowing uninvited accounts to enter
- Allowing two host devices
- Allowing multiple active guest devices
- Bypassing the rolling playback allowance
- Accepting stale host commands

Requests rejected due to overload must return retry information and must not leave partially created parties.

## 8. Security and privacy

- Every party must be private and absent from public discovery.
- Invite links must be opaque, unguessable, identity-bound, and valid for no more than 24 hours.
- A forwarded link must not authorize an account outside the invite roster.
- Authorization must be checked on initial connection and reconnection.
- All network communication must use TLS.
- Sensitive stored data must be encrypted.
- Party tokens must not contain readable user or content information.
- Creation, invitation, host transfer, device transfer, and access denials must produce audit events.
- APIs must have per-account, per-IP, per-device, and per-party rate limits.
- Logs and metric labels must not contain raw email addresses, phone numbers, access tokens, chat text, or invite links.

## 9. Data retention

- User-identifiable party and conversion data must be deleted or irreversibly anonymized within 30 days.
- Chat must be deleted when the party expires.
- Identifiable data in replicas, caches, search indexes, and backups is subject to the same retention policy.
- Aggregated content-popularity metrics may be retained longer only when individuals cannot be reconstructed.
- Deletion jobs must be monitored, auditable, and retryable.
- Retention failures must alert within one hour.

## 10. Observability

The platform must expose:

- Request rate, latency, error rate, and saturation for every service
- Active parties and connected users by region and cell
- Party creation throttling and rejection rates
- Invite authorization failures
- Host and guest lease conflicts
- Host disconnects and device transfers
- Playback drift at p50, p95, and p99
- Out-of-order and duplicate event rates
- Allowance lookup and reconciliation failures
- Playback-permit expiration and overrun
- WebSocket connection and reconnection rates
- Queue lag, dropped events, and retry volume
- Per-title party count and watch hours
- Sign-in and Premium-conversion funnels

Operational targets:

- Critical incidents detected within two minutes
- Alerts identify the affected region, cell, service, and client version
- Distributed tracing covers party creation, joining, host transfer, and allowance enforcement
- High-volume telemetry is sampled without sampling security, authorization, or quota failures
- Analytics outages must not block party playback

## 11. Release and resilience testing

Before launch, the system must pass:

- A 10-million-create-request test over 60 seconds
- A sustained test at 334,000 creation requests per second
- Popular-content hotspot tests
- Full-capacity 100-participant room tests
- Large-scale reconnect storms
- Availability-zone and regional failover exercises
- Host split-brain and device-transfer tests
- Duplicate and reordered event tests
- Rolling allowance boundary tests
- Invite-forwarding and unauthorized-access tests
- Dependency-failure and telemetry-outage tests
- Long-running 24-hour party tests

Production changes should use canary or progressive rollout, with automatic rollback when synchronization, authorization, quota correctness, or availability SLOs regress.

## 15 — User: audit request

@Superpowers audit this plan and suggest imrpovements

## 16 — Assistant: audit scope question

This is a **spike**: an audit and recommendation, not an implementation or new spec.

I’ll pressure-test the plan against peak-load math, CAP trade-offs, failure modes, SLO realism, privacy, and cost—then return ranked findings plus a revised NFR baseline. Is that the right scope?

## 17 — User: audit and scope summary

yes also summarise the scope of the project so i verify if the project is headed in a wrong direction

## 18 — Assistant: audit

## Audit verdict

The project is directionally sound: private, host-controlled parties; account-level guest allowance; single-device enforcement; and metrics-first validation are sensible.

The current plan has three major risks:

1. It treats a theoretical maximum of one billion viewers as though it were an established launch workload.
2. It applies strong consistency too broadly, which would reduce availability and greatly increase cost.
3. Several product rules remain ambiguous enough to change the architecture.

The system should use **strong consistency for authority and entitlement**, while keeping real-time delivery, social interactions, notifications, and analytics regional and asynchronously recoverable.

## Current project scope

As I understand it, the product is:

- A Premium user creates a private Watch Party.
- The host preselects the invitees; the room is not publicly discoverable.
- The maximum is currently interpreted as 100 total participants, including the host.
- Invite links expire after 24 hours and do not grant access to accounts outside the allowlist.
- Signed-out invitees must authenticate before joining.
- A Premium account can create at most one party in a rolling seven-day period.
- The party supports VOD and live content and can change content during the session.
- The host must remain Premium and present.
- The host controls play, pause, seeking, and live position.
- Only one host device may be authoritative.
- If the host disconnects or transfers devices, guest playback pauses temporarily.
- Each participant may use only one active device.
- Non-Premium users receive 24 hours of Watch Party playback in a rolling 30-day window across all parties.
- Chat and reactions are supported, with chat deleted when the party expires.
- Guests see a restrained Premium banner.
- The system measures content popularity, social-viewing interest, and Premium conversion.
- Identifiable analytics data is retained for 30 days.
- The stated peak is 10 million Premium users creating parties around the same time, including spikes around popular releases.

Out of scope for now:

- Advanced moderation
- Dynamic exclusion of popular titles
- Purchasing additional party creation rights
- Public parties and discovery
- Multiple active devices per participant

## Ranked audit findings

### 1. Critical: the capacity target is not sufficiently defined

Ten million simultaneous party creations does not automatically mean one billion simultaneous viewers.

There are three separate workloads:

- **Creation storm:** 10 million hosts create rooms.
- **Invitation storm:** as many as 990 million invitations are registered or delivered.
- **Join storm:** invitees connect when the content starts.

At full occupancy:

```text
10M rooms × 100 participants = 1B connections
```

The previous plan committed to this theoretical maximum without confirming it is a real concurrency requirement. One billion persistent connections would require a very different budget and infrastructure footprint than ten million created rooms.

Improvement: define separate committed limits for:

- Creation attempts per minute
- Simultaneously active rooms
- Average and p99 party size
- Maximum concurrent connections
- Joins per second during a premiere
- Host commands, reactions, messages, and heartbeats per second

Until real traffic estimates exist, one billion should be treated as a protected theoretical ceiling, not a launch SLO.

### 2. Critical: invitation processing could be larger than party creation

If all 10 million hosts select 99 guests:

```text
990M roster entries ÷ 60 seconds = 16.5M roster entries/second
```

Writing one database record and sending one notification per invitee synchronously would overwhelm the creation path.

Improvement:

- Store each party’s small allowlist as one party-local record or a small number of batches.
- Return party creation after the authoritative roster is stored.
- Generate individual invite links without creating a separate globally coordinated row for every link.
- Deliver email, SMS, and push notifications asynchronously.
- Rate-limit notification fan-out independently from room creation.

### 3. Critical: “host is the source of truth” needs refinement

The host should have **control authority**, but the host client should not be the canonical data store. Client clocks are unreliable, clients disconnect, and a modified client cannot be trusted.

Improvement:

- Host commands go to the party’s server-side authority.
- The server validates the current host lease.
- The server assigns `hostEpoch`, sequence number, and authoritative timestamp.
- Guests consume the server-approved state.
- The latest state remains available for late joining, reconnection, and device transfer.

### 4. High: global strong consistency is overused

Invite rosters, playback state, and host leases only need strong consistency within the party’s home region or processing cell. Requiring global consensus for every playback operation will increase latency and reduce availability during network partitions.

Use global consistency only for account-scoped rules:

- Premium entitlement
- Rolling seven-day creation restriction
- Rolling 30-day playback allowance
- Active Watch Party device ownership, if the device limit is global

Use regional strong consistency for:

- Party roster
- Party expiration
- Host lease
- Canonical playback snapshot
- Participant state

Use eventual consistency for:

- Chat and reactions
- Notifications
- Analytics and popularity aggregation

### 5. High: 15-second playback permits are too expensive

At one billion viewers, renewing a permit every 15 seconds means approximately 66.7 million permit operations per second. Even at 100 million viewers, it means 6.7 million per second.

Improvement:

- Permit only one active Watch Party session per account.
- Reserve playback allowance when the session begins.
- Record usage locally and checkpoint it every 60–120 seconds.
- Reconcile unused reservation when playback stops.
- Accept a bounded overrun, such as 60 seconds, during failures.

Because the allowance is a promotional control rather than financial billing, minute-level enforcement is likely a better trade-off than enormous global write traffic.

### 6. High: popular releases affect more than Watch Party services

Partitioning Watch Party data by `partyId` avoids a database hotspot, but a premiere can still overload:

- Authentication
- Subscription entitlement
- DRM licensing
- Playback authorization
- Manifest generation
- CDN origin
- Notification delivery
- Analytics partitioned by `contentId`

Improvement:

- Pre-scale and pre-warm these dependencies for scheduled releases.
- Cache signed entitlement results for short periods.
- Partition analytics using a salted content key.
- Ensure Watch Party never relays the video stream itself.
- Establish independent rate limits and circuit breakers for each dependency.

### 7. High: content eligibility must exist from the first release

Allowing every title initially and adding exclusions later could create licensing or commercial problems, especially for live sports, pay-per-view, premieres, or region-restricted content.

Improvement: add an eligibility policy from day one:

```text
watchPartyEligible
guestSponsorshipEligible
allowedRegions
allowedSubscriptionTiers
maximumGuestPlayback
```

All fields can initially default to permissive values. This avoids an architectural migration when popular content must be excluded.

### 8. High: private invitation identity is unresolved

The design requires both preselected invitees and signed-out visitors. The system must know how an invitee is selected before authentication.

Possible models:

- Existing platform account ID
- Email address
- Phone number
- Contact-specific invitation token claimed by the first matching account

A generic room link is not sufficient for a private allowlist.

Recommendation: bind each invitation to an existing account ID or verified email/phone hash. Authentication must resolve to that identity before party information is disclosed.

### 9. Medium: availability targets are internally inconsistent

A `99.995%` monthly SLO allows roughly 2.2 minutes of downtime. A stated regional recovery time of two minutes could consume almost the entire monthly error budget in one incident.

Improvement:

- Use `99.99%` for creation, joining, authority, and synchronization.
- Use `99.9%` for chat, reactions, notifications, and analytics.
- Define availability through successful user operations, not merely healthy server processes.
- Measure each region independently as well as globally.
- Include dependency failures in the SLO unless explicitly excluded.

### 10. Medium: minimum chat safety cannot be completely postponed

A private room with up to 100 people can still produce harassment, spam, and illegal content. Immediate deletion also makes incident investigation difficult.

The smallest safe MVP is either:

- Reactions only, with chat postponed; or
- Chat with rate limiting, blocking, reporting, and a documented short investigation-retention policy

Full moderation can remain future scope, but abuse controls should not.

### 11. Medium: conversion measurement does not establish causality

A purchase within 30 days of party participation may have happened without Watch Party. Last-touch attribution will overstate the feature’s impact.

Improvement:

- Maintain exposed and control cohorts.
- Track invite opened, authenticated, joined, meaningful playback, banner shown, banner clicked, and purchase.
- Report both attributed conversion and incremental conversion lift.
- Separate Watch Party content popularity from overall platform popularity.

### 12. Medium: high-cardinality observability could become a failure source

User IDs and party IDs must not become metric labels at this scale. That would make the metrics platform extremely expensive or unstable.

Improvement:

- Metrics: aggregate by region, cell, content category, client version, and failure type.
- Logs: searchable party correlation IDs with sampling.
- Traces: sample normal requests, retain all critical failures.
- Audit records: retain authorization and entitlement decisions according to privacy policy.

## Recommended system direction

Use four distinct planes:

```text
Global account plane
  Premium status, weekly creation guard, playback budget,
  active-device ownership

Regional party plane
  Party roster, expiry, host lease, canonical playback state

Real-time edge plane
  Connections, ordered state delivery, reconnection, fan-out

Asynchronous data plane
  Notifications, chat, reactions, analytics, conversion processing
```

This provides consistency where incorrect behavior would breach privacy or entitlement while preserving availability for playback delivery.

During a partition:

- New creation or joining fails closed when authorization cannot be confirmed.
- An existing party continues for a short, bounded lease.
- If the host lease cannot be renewed, guests pause.
- Chat and reactions may be delayed or temporarily unavailable.
- Analytics buffers locally and catches up later.
- Privacy, device limits, and playback limits are never bypassed.

## Revised capacity profiles

Instead of one maximum, test these independently:

1. **Creation spike**
   - 10 million creation attempts in 60 seconds
   - Approximately 167,000 requests/second
   - Test at 2× headroom

2. **Invitation spike**
   - Up to 990 million allowlist entries
   - Roster persistence is synchronous and batched
   - Notification delivery is asynchronous

3. **Premiere join spike**
   - Define a percentage of invitees joining over five minutes
   - Test authentication, DRM, entitlement, and real-time connections together

4. **Steady active playback**
   - Host updates primarily on state changes
   - Periodic snapshots rather than continuous position broadcasts
   - Guests calculate expected position using server timestamps

5. **Reconnect storm**
   - Simulate a gateway, availability-zone, and regional failure
   - Clients reconnect with randomized backoff
   - Each client retrieves one current snapshot rather than replaying the complete event history

## Scope decisions still requiring confirmation

These should be resolved before architecture is finalized:

1. Does the 100-person limit include the host?
2. Does the 24-hour room lifetime begin at creation or first guest join?
3. Does the rolling seven-day restriction begin at creation or only after the first guest joins?
4. Can an unused or cancelled room be replaced?
5. Is the one-device rule global to Watch Party or only within a particular party?
6. How are invitees selected if they do not yet have platform accounts?
7. What is the committed concurrent-viewer target, distinct from the theoretical one-billion maximum?
8. Is reactions-only acceptable for MVP, or is chat mandatory?
9. What bounded playback overrun is acceptable during failure—15 seconds, 60 seconds, or longer?

The project is not headed in the wrong direction, but it should avoid designing every component as a globally consistent one-billion-user system. The better direction is a globally consistent account-control layer, regional strongly consistent party authorities, and highly available asynchronous delivery around them.

## 19 — User: audit clarifications

1. yes includes the host
2. begins at the creation but the room will be marked as used after the firs tguest joins
3. no from the creation start
4. yes if the room is cleanedup before
5. Im not sure what you mean by this. The watch parties are individual things no two watchparties share anything. there will be a host for every watch party which means a device where the creator of the party is logged in.
6. thye would have to atleast provide their email account. Then the login/signup confirms their identity for the email
7. keep it as it is.
8. yes chat is mandatory
9. keep it as low as possible

## 20 — Assistant: scope updates and device clarification

These answers close most of the scope gaps. I would formalize them as follows.

## Confirmed scope updates

- A party contains at most **100 people total**: one host and up to 99 invitees.
- `expiresAt = createdAt + 24 hours`.
- The party becomes `used` when the first guest successfully joins.
- The seven-day creation restriction begins when the party is created.
- An unused party may be deleted and its creation restriction released.
- Once a guest joins, deleting or ending the party does not release the restriction.
- Guest joining and unused-party cleanup must use an atomic transaction so they cannot race.
- Invitees are selected using email addresses.
- After login or signup, the platform verifies that the account’s verified email matches an invitation.
- Email addresses must not appear in invite tokens; store an encrypted or keyed-hash representation.
- One billion concurrent participants remains a hard capacity target.
- Chat remains mandatory.
- Minimum chat safeguards—authentication, rate limiting, message-size limits, spam protection, blocking/reporting, and payload validation—must therefore be launch requirements even if advanced moderation is deferred.

For playback-cap enforcement, “as low as possible” needs a measurable target. I recommend:

- Normal operation: stop exactly at the calculated allowance boundary.
- Failure or delayed-event case: p99 overrun below 15 seconds.
- Absolute maximum overrun: 30 seconds.
- Any uncertain entitlement eventually fails closed.

## One remaining clarification

Consider Alice being invited to Party A and Party B, which overlap:

- Can Alice watch Party A on her phone and Party B on her laptop simultaneously?
- Or may Alice have only one active Watch Party session across the entire platform?

I recommend **one active Watch Party session per account globally**. Joining Party B would disconnect Alice from Party A. This makes the one-device rule unambiguous and allows tight enforcement of the shared rolling 24-hour playback allowance without globally coordinating multiple simultaneous streams for the same account.

## 21 — User: concurrent parties permitted

yes they can watch both but both of them add up while tracking their watch time and the limit.

## 22 — Assistant: shared quota correction

Understood. Device ownership is therefore **party-scoped**, while playback allowance is **account-scoped**.

Updated requirement:

- An account may participate in multiple Watch Parties simultaneously.
- Within each party, the account may have only one active device.
- Different parties may use different devices for the same account.
- Every non-Premium playback session consumes the same account-level allowance.
- Concurrent consumption is additive.

Example:

```text
Party A watched for 60 minutes
Party B watched concurrently for 60 minutes
Total allowance consumed = 120 minutes
```

If two sessions are active with ten minutes remaining, the allowance depletes at two seconds per wall-clock second, so both sessions can continue for approximately five minutes.

## Quota consistency implications

The quota service must:

- Maintain one strongly consistent playback budget per account.
- Track all active Watch Party sessions for that account.
- Atomically register session start, stop, and heartbeat events.
- Deplete allowance at:

```text
elapsed time × number of active playback sessions
```

- Push a revised expiration deadline whenever a concurrent session starts or stops.
- Stop all applicable sessions when the shared allowance is exhausted.
- Prevent delayed or duplicate usage events from charging twice.
- Use an account-specific sequence number and idempotency key for every usage update.

During a quota-service partition:

- New playback sessions are denied until allowance can be reserved.
- Existing sessions may continue only until their short-lived allowance lease expires.
- All sessions pause if the lease cannot be renewed.
- Combined overrun across concurrent sessions should remain below the previously defined 30-second absolute limit.

This confirms that Watch Parties do not share room state, membership, or playback control, but they do share the participating account’s rolling playback allowance.

## 23 — User: detailed plan and documentation request

@Superpowers if you are clear with the intent of this, create a detailed plan which includes the original intent of the feature, the findings and the requirements. Also modify it to make sure that the result is testable and demoable for all the edge and the corner cases you can think of. Jot down every bit of detail is in the markdown files form what you learnt from this whole discussion. At the end I should be able to demo it to an interviewer in a videocall. Ask for any input such as test data etc. in the process. Any other agent who is picking the things up from this should have not problem understanding everything.Also make sure you divide the context into multiple markdown files maybe you can also export the whole chat histry of this conversation

## 24 — Structured questions and user answers

Assistant asked:

1. “What should the interviewer demo run as?” Options: Local web app (Recommended); Hosted web app; Backend and dashboard.
2. “Which implementation stack should the handoff plan specify?” Options: TypeScript (Recommended); Java and React; Python and React.
3. “What video, identity, and invitation data should the reproducible demo use?” Options: Seeded sandbox (Recommended); I provide assets; Real integrations.

User-selected answers returned by the question tool:

```json
{
  "test_media": "Seeded sandbox (Recommended)",
  "demo_format": "Local web app (Recommended)",
  "technology": "TypeScript (Recommended)"
}
```

After inspecting environment, assistant asked:

“Docker is unavailable here. Which setup should the demo plan target?” Options: Node-only demo (Recommended); Install Docker; Managed databases.

User-selected answer: **Install Docker**.

The complete subsequent planning responses are preserved in the following continuation sections.

## 25 — Assistant: first detailed proposed plan

The following block reproduces the assistant's proposed-plan content. It was a plan, not evidence that files or application features existed.

<proposed_plan>
# Watch Party: documentation, implementation, testing, and interview demo plan

## 1. Goal and agreed scope

Build a local TypeScript web application that demonstrates private, synchronized viewing sponsored by a Premium host. Produce a self-contained Markdown documentation package so another engineer can implement, operate, test, and explain the project without this conversation.

The business objective is to attract people interested in group viewing, measure content preferences, and understand subsequent Premium conversion. Guests receive temporary sponsored access rather than unrestricted Premium access.

The demo must demonstrate real browser playback, invitation verification, concurrency rules, failure recovery, and observable results. Production architecture must address 10 million simultaneous parties and up to one billion participant connections. Local tests must clearly distinguish measured results from production capacity estimates.

### Product rules

| Area | Agreed behavior |
|---|---|
| Privacy | Private rooms with an email-based invitation allowlist |
| Capacity | One host and at most 99 invited accounts |
| Authentication | Visitors must sign in and verify the invited email before entering |
| Invitations | Forwarding a link does not authorize a different account |
| Lifetime | Party and invitations expire 24 hours after creation |
| Used status | First successful guest admission permanently marks the room used |
| Creation restriction | Rolling seven days from creation |
| Unused cancellation | Cleanup of an unused room releases its creation restriction |
| Used cancellation | Ending or deleting a used room does not release the restriction |
| Host | Premium creator, controlling playback from one device per party |
| Host disconnect | Guest playback pauses; another creator device may explicitly take over |
| Guest device | One active device per account within each party |
| Multiple parties | An account may participate in different parties simultaneously |
| Guest allowance | 24 playback hours per account in a rolling 30-day window |
| Concurrent consumption | Overlapping playback in different parties adds together |
| Content | VOD, live playback, and changing content within a party |
| Social | Chat and emoji reactions |
| Conversion | Subtle Premium banner; no mandatory purchase interruption |
| Retention | Identifiable analytics retained for 30 days; chat deleted at party expiration |

Expired or cancelled parties cannot be reopened. A used party remains subject to its original weekly restriction even if its content ends early.

Defaults needed to complete the design:

- Freeze the invitation roster at creation; do not support adding or replacing invitees in v1.
- Normalize email by trimming whitespace and case-folding; do not merge provider-specific aliases or remove dots.
- An invitee’s registered account must possess that verified email.
- Any successful guest admission marks the party used, including admission by a guest who cannot start playback because their allowance is exhausted.
- After allowance exhaustion, guests may remain in chat.
- Premium guests do not consume sponsored allowance.
- Device transfers require an explicit action.
- The host account may participate in other parties; authority and device leases remain scoped to each party.
- Removing invitees, transferring party ownership, advanced moderation, paid creation overrides, and public discovery remain outside v1.

## 2. Markdown documentation package

Create the following files during execution. Each file must identify its dependencies, requirement IDs, decisions, and verification evidence.

| File | Required contents |
|---|---|
| `docs/watch-party/README.md` | Reading order, project summary, setup links, demo entry point, implementation status |
| `01-product-intent-and-scope.md` | Business intent, personas, journeys, confirmed rules, exclusions, glossary |
| `02-discussion-record.md` | Chronological record of visible user/assistant discussion, corrections, and decisions |
| `03-requirements.md` | Numbered functional requirements, acceptance criteria, and requirement-to-test mapping |
| `04-non-functional-requirements.md` | SLO definitions, consistency boundaries, capacity model, privacy, recovery, cost assumptions |
| `05-audit-and-decisions.md` | Audit findings, rejected approaches, selected alternatives, reasoning, unresolved external constraints |
| `06-architecture-and-failure-model.md` | Local and production architecture, trust boundaries, state ownership, partition behavior |
| `07-data-model-and-contracts.md` | Tables, constraints, transactions, HTTP endpoints, socket events, error codes |
| `08-implementation-plan.md` | Ordered implementation tasks, exact files, interfaces, test examples, commands, expected outcomes |
| `09-test-strategy-and-case-catalog.md` | Fixtures, boundary/race/failure tests, coverage matrix, load profiles |
| `10-observability-and-experiments.md` | Event dictionary, dashboards, alerts, attribution, experiments, retention |
| `11-local-setup-and-operations.md` | Windows setup, Docker prerequisite, migrations, seeds, reset, troubleshooting, recovery |
| `12-interviewer-demo.md` | Timed walkthrough, browser roles, fault demonstrations, expected evidence, fallback |
| `13-production-capacity-and-limitations.md` | Capacity calculations, production evolution, dependencies, measured versus projected claims |
| `14-handoff-and-evidence.md` | Completion checklist, known limitations, test outputs, screenshots, next-agent instructions |

Use stable identifiers such as `FR-INV-001`, `NFR-QUOTA-001`, and `TC-QUOTA-001` throughout. Every mandatory requirement must map to implementation work and at least one verification method.

The discussion record is a reconstruction of visible conversation messages, clearly distinguishing user decisions from assistant proposals. It must not claim to be an official export, include hidden reasoning, or silently treat superseded suggestions as requirements.

## 3. Architecture and implementation work

### Technology and environment

Use:

- Node.js 24 and TypeScript.
- React with Vite for the browser application.
- Fastify for HTTP, with WebSockets for live events.
- PostgreSQL for authoritative transactions.
- Redis for transient connection routing and fan-out.
- Mailpit for local invitation and verification emails.
- FFmpeg for generating licensed/sample VOD variants and a simulated live HLS feed.
- Vitest for domain and integration tests.
- Playwright for browser tests.
- k6 for controlled load profiles.
- Docker Compose for supporting services.

Docker installation is a user-completed prerequisite. It is unavailable in the current environment. Use `npm.cmd` in documented Windows commands to avoid the observed PowerShell launcher issue.

The local app uses one backend authority, PostgreSQL transactions, and Redis fan-out. Document the production evolution to partitioned party authorities; do not simulate a globally distributed deployment by adding unnecessary local services.

### A. Domain model and lifecycle

Define authoritative records for:

- Accounts, verified emails, and Premium entitlement.
- Parties, creation timestamps, expiry, used status, and lifecycle.
- Invitation roster and claimed account identities.
- Creator eligibility reservation.
- Host and guest device leases.
- Playback state and host epoch.
- Sponsored usage intervals and outstanding reservations.
- Purchase simulation and analytics outbox.

Party lifecycle: `ACTIVE_UNUSED → ACTIVE_USED → ENDED`, with expiration available from either active state. Cancellation of an unused party releases creator eligibility atomically.

A PostgreSQL transaction must serialize first guest admission against unused-party cleanup. Exactly one outcome wins:

- Admission succeeds and cancellation cannot release the weekly restriction.
- Cancellation succeeds and admission is rejected.

Separate authorization expiry from physical deletion. TTL cleanup delays must never grant extra room lifetime.

### B. Authentication, invitations, and privacy

Implement passwordless email verification using Mailpit locally.

- Signed-out invite links enter authentication without disclosing private party details.
- Verification codes expire, are single-use, and have attempt limits.
- Bind redeemed invitations to verified account identity.
- Store opaque invitation tokens as hashes.
- Authorize every HTTP operation and socket connection.
- Do not expose roster emails to guests.
- Do not include tokens or email addresses in logs.

Local identity switching is available only through the demo operator interface and is clearly labeled as a sandbox shortcut.

### C. Device leases and host authority

Use atomic lease acquisition and monotonically increasing fencing epochs.

- One host lease per party.
- One guest lease per `(partyId, accountId)`.
- Same account may hold guest leases in separate parties.
- Explicit transfer invalidates the prior device.
- All playback commands must match the current host epoch.
- Stale devices cannot control playback after reconnection.

Host controls are authoritative inputs. The server validates commands and assigns canonical timestamps and ordering.

Host authority must expire within five seconds after the last successful renewal. Clients pause on authority expiry; reconnection restores a snapshot but does not silently restart playback.

### D. Synchronization and media

Maintain a canonical snapshot containing:

`partyId`, `contentId`, content revision, host epoch, sequence, play/pause state, anchor position, server timestamp, and playback rate.

- Guests calculate expected VOD position from the anchor.
- Late joiners receive a snapshot before playback.
- Estimate server-clock offset using request round trips.
- Apply small playback-rate corrections for moderate drift.
- Seek for drift above two seconds.
- Ignore stale epochs and sequences.
- Load a fresh snapshot after reconnect or content revision change.

For live content, synchronize using a shared media timeline and program timestamps. Clip seeking to the available DVR window and report when the requested position is unavailable. Account for device autoplay restrictions and show an explicit “Start playback” control when necessary.

Use actual local HLS for the live demonstration. Explain that local media lacks commercial DRM and does not validate production licensing behavior.

### E. Rolling allowance with concurrent sessions

Use a strongly consistent account-level quota ledger.

- Record playback intervals, preserving enough timing detail for exact rolling-window calculations.
- Sum overlap with `(now − 30 days, now]`; overlapping sessions contribute separately.
- Atomically reserve disjoint allowance slices before issuing playback permits.
- Ensure total confirmed consumption plus outstanding reservations never exceeds available allowance.
- Unused reservations are reclaimed only after expiry or safely reconciled completion.
- Deduplicate usage reports and prevent old device epochs from charging new sessions.
- Exclude paused, disconnected, and buffering time through validated player reports, with conservative reservation accounting during uncertainty.
- Near exhaustion, reduce permit length rather than granting a full renewal.

Local demo default: permits contain at most five playback seconds. Refresh before expiry with jitter; stop locally when no valid permit remains. The final reservation ends at the exact remaining allowance boundary.

Differentiate three guarantees:

1. No duplicated or overspent quota reservations.
2. Normal browser playback stops at its permitted deadline, tested with a one-second tolerance.
3. Tamper-resistant production enforcement requires integration with media authorization/DRM. A browser-only timer cannot guarantee this against a modified client.

Do not claim a universal 30-second aggregate overrun bound based solely on short leases. Document media buffering, clock uncertainty, and concurrent-session count when stating an enforceable bound.

### F. Chat, reactions, and Premium conversion

- Authenticate membership for every social event.
- Bound messages to 2,000 characters.
- Rate-limit chat to five messages per ten seconds per account per party.
- Escape displayed text; reject unsupported payloads.
- Assign server message IDs and deduplicate retries.
- Reactions may be coalesced or dropped during overload.
- Display chat history only for the active room.
- Remove chat at party expiration and test worker recovery after interruption.

Provide the mandatory chat experience with rate limits and input safety. Document reporting/blocking as recommended follow-up rather than silently expanding the previously agreed moderation scope.

Simulate purchase locally. Premium activation immediately changes future quota authorization; previously consumed sponsored usage remains historical data.

### G. Contracts and operator controls

Document HTTP interfaces for authentication, party creation, cancellation, invitation redemption, admission, snapshots, device transfer, quota, and purchase simulation.

Document socket commands/events for:

- Host playback commands and accepted state
- Participant presence
- Host unavailable/transferred
- Device replaced
- Chat and reactions
- Quota reservation/depletion
- Party expiration
- Reconnect snapshot

Use structured errors: `NOT_INVITED`, `PARTY_EXPIRED`, `CREATION_COOLDOWN`, `DEVICE_IN_USE`, `STALE_HOST`, `HOST_UNAVAILABLE`, and `ALLOWANCE_EXHAUSTED`.

The local operator panel provides deterministic controls for advancing domain time, injecting latency, disconnecting sockets, suppressing quota renewal, restarting workers, and inspecting state. Keep media time separate from simulated business time.

### Delivery sequence

Implement independently testable milestones:

1. Workspace, containers, migrations, fixtures, test harness, and documentation index.
2. Identity, invitations, lifecycle, creation restriction, and cancellation races.
3. Device leasing, host transfer, and ordered playback state.
4. Real VOD and live playback with synchronization.
5. Account quota reservations and concurrent-party consumption.
6. Chat, reactions, conversion simulation, and retention workers.
7. Dashboards, failure injection, browser scenarios, and load scripts.
8. Full documentation review and rehearsed interview demo.

Each implementation task includes consumed/produced interfaces, failing test, minimal implementation, passing command, expected result, and review checkpoint. Maintain a lockfile and record exact dependency versions when scaffolding.

## 4. Test data and acceptance evidence

Seed synthetic identities:

- Two Premium hosts.
- Two guests able to join different parties concurrently.
- A guest with nearly exhausted allowance.
- A guest already exhausted.
- A verified but uninvited account.
- An invitation awaiting email verification.
- A 99-invitee room and a rejected 100-invitee creation.
- Used, unused, expired, paused, and live rooms.
- Usage intervals immediately before, at, and after the rolling-window boundary.

All generated addresses use reserved test domains. Include three short sample titles and a live playlist. Record media provenance and avoid dependence on external media URLs.

Provide commands for:

```text
npm.cmd run dev
npm.cmd run seed
npm.cmd run demo:reset
npm.cmd run test:unit
npm.cmd run test:integration
npm.cmd run test:e2e
npm.cmd run test:load:smoke
```

Reset must touch only this project’s named local containers, database, and media output.

### Required test catalog

| Category | Cases |
|---|---|
| Identity | Signed-out flow, wrong email, reused verification code, expired code, case normalization, forwarded invite |
| Privacy | Unauthorized APIs/socket events, token guessing, no roster disclosure, no tokens in logs |
| Capacity | Exactly 99 guests accepted; 100 invitees rejected; duplicate emails rejected |
| Lifecycle | Expiry boundary, delayed cleanup, first guest marks used, cancel/join race, duplicate create retry |
| Cooldown | Seven-day boundary, unused cleanup releases restriction, used cleanup preserves it |
| Devices | Duplicate tabs, explicit transfer, simultaneous transfers, stale socket reconnect, separate-party participation |
| Host | Disconnect, silent network failure, takeover race, delayed old command, Premium entitlement removal |
| VOD | Play/pause/seek, late join, buffering, autoplay denial, content change, duration boundary |
| Live | Delayed host, DVR limit, discontinuity, playlist restart, unavailable seek target |
| Quota | Concurrent parties, final partial second, duplicates, reordered reports, crash after reservation, stopped-session refund |
| Rolling window | Partial interval expiry, exact 30-day boundary, overlapping sessions, old usage restoring allowance |
| Failures | Redis outage, PostgreSQL outage, worker restart, reconnect storm, lost acknowledgement |
| Social | Injection text, oversized messages, flood, retry duplication, party isolation, expiry deletion |
| Analytics | Duplicate delivery, delayed purchase, identity retention, missing events, operator traffic exclusion |

Use property-based tests for quota invariants and lifecycle transitions. Use real PostgreSQL integration tests for transactional races rather than relying on mocked repositories.

A scenario passes only when both browser behavior and authoritative state agree. Capture test reports and representative screenshots without recording real credentials.

## 5. Production NFRs, observability, and capacity claims

Use strong consistency for privacy, creation eligibility, party authority, device ownership, and account quota reservations. Use asynchronous delivery for analytics, notifications, reactions, and recoverable presence.

Proposed targets:

- Core monthly availability: 99.99%.
- Chat and reactions: 99.9%.
- Party creation p99: one second.
- Admission after authentication p99: three seconds.
- Host command delivery p99: 750 milliseconds within the stated supported regional network envelope.
- Late-join convergence p99: five seconds after the player becomes ready.
- Playback drift: 99% of playing guests within two seconds of the canonical timeline.
- Host loss: pause within five seconds of last valid lease renewal.
- New authorization fails closed when authoritative verification is unavailable.

Keep production recovery targets consistent with actual replication: zero data loss for acknowledged account-control transactions requires durable consensus and may sacrifice availability during partitions. Do not promise zero regional RPO from asynchronous replicas.

Capacity planning must include:

- Ten million creations in 60 seconds: approximately 166,667/second.
- A 2× creation stress profile: approximately 333,334/second.
- Up to 990 million invitation identities.
- One billion connections at full room occupancy.
- Five-second permit renewal at one billion sponsored sessions: up to 200 million renewals/second before optimization.
- DRM, login, entitlement, CDN, notifications, and analytics dependencies.

Document that this quota load is a major production tradeoff. Shard by account, place authority near account ownership, batch operations where safe, and pre-scale before premieres. Longer reservations improve cost and outage tolerance but must preserve budget correctness.

Measure local throughput honestly. Large-scale results remain estimates until tested on provisioned infrastructure.

Dashboards show:

- Active rooms, participants, and connections.
- Join latency, command latency, drift, buffering, reconnects.
- Host and device conflicts.
- Quota consumed, reserved, remaining, and failed renewals.
- Creation throttles and dependency health.
- Per-title unique viewers and sponsored watch hours.
- Invitation-to-viewing funnel and Premium conversions.

Use party/account correlation IDs in controlled logs, never high-cardinality metrics labels.

Analytics delivery uses a transactional outbox and idempotent consumers. Distinguish attributed conversions from experimentally measured incremental conversion.

Delete identifiable analytics after 30 days. Enforce retention in source stores and derived stores; document backup expiry. The 30-day conversion window cannot justify retaining a user’s old activity indefinitely. Use bounded cohort records within retention and anonymous aggregates afterward.

## 6. Interview demonstration and handoff

Prepare a 12–15 minute walkthrough:

1. Explain the business objective and consistency boundaries.
2. Create a room as a Premium host and inspect its invitation email.
3. Join as an invited guest; reject a forwarded link for another account.
4. Demonstrate VOD synchronization and late joining.
5. Disconnect the host; show guests pause.
6. Transfer authority and reject commands from the old host device.
7. Open a second party for the same guest and show additive quota consumption.
8. Exhaust the shared allowance; playback stops while chat remains usable.
9. Demonstrate live playback behind the live edge.
10. Advance time to party expiry and demonstrate chat deletion.
11. Show metrics, traces, and one automated race-test result.
12. Explain the production scale calculation and the limits of the local evidence.

Provide a five-minute shortened route and a fallback using saved test evidence if media playback fails during the call.

Final handoff acceptance:

- All documents are cross-linked and internally consistent.
- Every mandatory requirement has a test or explicitly identified production validation.
- Fresh setup instructions are verified on Windows after Docker is available.
- Reset and seeded scenarios are reproducible.
- Automated checks pass with recorded evidence.
- Demo shortcuts are visibly separated from production behavior.
- Another engineer can follow the task order without inventing product rules.
- Documentation states that the Markdown files and app are to be created during execution; Plan Mode has not written them.

</proposed_plan>

## 26 — User: offload coding, document everything

I want to offload the coding task to a different coding agent. I want you to make a clear documentation of your thinking and all the plan into multiple markdown files. List everything and I mean everything

## 27 — Assistant: documentation-only plan

I can prepare the complete handoff as Markdown files without implementing the app. **Plan Mode currently prevents writing files**, so nothing has been saved yet. Switch out of Plan Mode to let me create the documentation in this workspace; your request already authorizes that work.

The documentation will include decisions, rationale, alternatives, calculations, and limitations. It can preserve the visible conversation, but cannot include private internal reasoning or claim to be an official conversation export.

The remainder of this response was a proposed documentation-only plan, reproduced next.

<proposed_plan>
# Documentation-only handoff for another coding agent

## Deliverable and boundaries

Create a complete, cross-linked documentation package under `docs/watch-party/`. Do not implement application code, install dependencies, provision infrastructure, or commit changes.

The package must let a new coding agent understand the business objective, implement the application, verify correctness, and prepare a reproducible interview demonstration without reading this conversation.

Preserve all confirmed user requirements. Clearly label recommended defaults, superseded assistant suggestions, unresolved production limitations, and unverified performance targets.

## File inventory

### `README.md` — entry point

Include:

- One-paragraph project description.
- Business objective and intended interview outcome.
- Reading order for implementers, reviewers, and demo operators.
- Links to every document.
- Current state: empty repository, no application implemented.
- Environment facts: Windows, Node.js 24.13.1, npm 11.8.0, Docker unavailable when inspected.
- The observed npm PowerShell launcher permissions issue and use of `npm.cmd`.
- User-selected stack and Docker prerequisite.
- Documentation precedence and conflict-resolution rules.
- Explicit instruction that documentation targets do not constitute verified implementation.

### `01-original-intent-and-product-context.md`

Capture the original request and how it evolved:

- Premium-only party creation.
- Premium-sponsored access for non-Premium guests.
- Private social viewing across VOD and live content.
- Audience acquisition through existing users.
- Interest in group viewing and content preferences.
- Content popularity measurement.
- Premium conversion measurement.
- Subtle purchase banner rather than interruptive prompts.
- Future exclusion of popular content.
- Future paid override of creation limits.
- Distinction between business objectives and technical mechanisms.
- Primary user journeys and definitions of success.

### `02-confirmed-scope-and-glossary.md`

Record the complete accepted scope:

- Maximum 100 people including the host.
- Preselected email-based invitees.
- Authentication and verified invited email required.
- Party and invitation expiry 24 hours from creation.
- First guest admission marks a room used.
- Seven-day creation restriction measured from creation.
- Cleanup of unused rooms permits replacement.
- Used rooms retain their creation restriction.
- Premium host present throughout sponsored playback.
- Explicit host-device transfer.
- Pause during host absence or transfer.
- One active device per account per party.
- Concurrent participation across different parties permitted.
- Shared, additive account-level sponsored allowance.
- 24 hours of playback in a rolling 30-day window.
- Host-controlled VOD/live position and content changes.
- Mandatory chat and reactions.
- Chat deletion at party expiration.
- Thirty-day retention for identifiable analytics.
- Ten million concurrent parties and up to one billion connections as the production target.
- Local web application as the interview demonstration.

Define account, device session, host authority, invitee, admission, used room, playback consumption, reservation, rolling window, expiration, cancellation, and cleanup.

Separate confirmed scope from defaults selected to complete the design.

### `03-decisions-assumptions-and-open-constraints.md`

For every decision, provide:

- Stable decision ID.
- Source: user confirmation or assistant recommendation.
- Selected behavior.
- Reason.
- Alternatives considered.
- Consequences.
- Related requirements and tests.

Explicitly record these defaults:

- Invitation roster frozen at creation.
- Email normalization without provider-specific alias merging.
- Admission marks used even if allowance prevents playback.
- Premium guests exempt from sponsored usage.
- Exhausted guests retain chat access.
- Explicit device transfer.
- No automatic replacement host from a guest account.
- Party creator remains the owner.
- Local sandbox purchase simulation.
- Sample media rather than commercial streaming integration.

Document remaining external constraints rather than inventing answers:

- Production hosting/provider selection.
- Budget and provisioning for billion-connection validation.
- Commercial content rights and DRM.
- Production identity, email, purchase, and entitlement integrations.
- Supported device/network envelope for synchronization SLOs.
- Legal/privacy review of retention and attribution policies.

These do not block the local demonstration.

### `04-functional-requirements.md`

Provide uniquely numbered requirements, each with:

- Actor and preconditions.
- Trigger.
- Successful behavior.
- Failure behavior.
- Authoritative state.
- Acceptance criteria.
- Related API/event.
- Related test IDs.

Cover creation, cooldown, cleanup, invitation verification, enrollment, privacy, device ownership, host transfer, content selection, synchronization, late joining, live DVR behavior, quota, chat, reactions, Premium banner, conversion simulation, expiry, and retention.

Specify exact boundary semantics and idempotent retry behavior.

### `05-non-functional-requirements.md`

Define measurable targets and their measurement boundaries:

- Consistency by operation.
- Availability SLIs and SLOs.
- Latency and synchronization targets.
- Recovery objectives.
- Partition behavior.
- Capacity and burst envelopes.
- Admission control and overload behavior.
- Security and privacy requirements.
- Retention enforcement.
- Operational observability.
- Deployment and compatibility.
- Local demonstration targets versus production targets.

Explain why authority, access, and quota fail closed when they cannot be verified.

Avoid contradictory promises such as zero regional data loss with only asynchronous replication.

### `06-audit-findings-and-corrections.md`

Preserve every material audit finding:

- Creation concurrency versus arrival rate.
- Billion-viewer capacity interpretation.
- Invitation fan-out workload.
- Host authority versus canonical server state.
- Excessive global consensus.
- Quota renewal amplification.
- Popular-title dependency hotspots.
- Need for an extensible content eligibility policy.
- Invitation identity binding.
- Availability and recovery budget mismatch.
- Chat scope and minimum input safety.
- Attribution versus causality.
- High-cardinality telemetry.
- Shared quota across independent parties.
- Unsafe reliance on client-only enforcement.
- Need for atomic quota reservations.
- Rolling-window restoration of old allowance.
- Privacy retention versus conversion attribution tension.

For each finding, identify severity, evidence, recommendation, final disposition, and verification.

Preserve superseded proposals as historical context, not active requirements.

### `07-architecture-and-trust-boundaries.md`

Describe local and production architectures separately.

Local:

- React/Vite browser app.
- Fastify HTTP/WebSocket backend.
- PostgreSQL authority.
- Redis routing/fan-out.
- Mailpit email verification.
- Local sample VOD and simulated live HLS.
- Operator dashboard and controlled fault injection.

Production:

- Account authority partitioned by account.
- Party authority partitioned by party.
- Regional connection gateways.
- CDN/media authorization dependencies.
- Asynchronous notification and analytics processing.
- Cell-based failure isolation.
- Regional failover and ownership fencing.

Include small diagrams for service ownership, joining, host takeover, quota reservation, and analytics outbox flow.

Document trust boundaries and authorization checks at every entry point.

### `08-state-machines-and-invariants.md`

Define lifecycle transitions for:

- Party.
- Invitation.
- Creator cooldown.
- Host device.
- Guest device.
- Playback.
- Quota reservation.
- Authentication challenge.
- Purchase simulation.
- Retention job.

List invariants, including:

- No unauthorized party admission.
- No more than 100 distinct party participants.
- One current host device per party.
- One active guest device per account per party.
- No stale host command accepted.
- No used-room cleanup releasing the cooldown.
- No duplicated quota charges.
- No overspending through simultaneous reservations.
- No expired room authorizing playback.
- No cross-party chat delivery.

Specify transaction boundaries and ordering for races.

### `09-data-model-and-retention.md`

Specify tables, relationships, indexes, uniqueness constraints, timestamps, and transaction ownership for:

- Accounts and verified email identities.
- Premium entitlement.
- Parties and creator eligibility.
- Invitations.
- Participant sessions.
- Device leases and epochs.
- Playback snapshots.
- Usage intervals.
- Quota reservations.
- Outbox and deduplication records.
- Chat.
- Analytics.
- Demo scenarios.

Define storage of hashed tokens, encrypted or keyed email representations, retention schedules, cleanup recovery, and backup implications.

Separate access expiration from physical deletion.

### `10-http-websocket-and-error-contracts.md`

Define concrete versioned contracts for:

- Email verification.
- Party creation and cancellation.
- Invitation redemption.
- Admission and departure.
- Snapshot retrieval.
- Device transfer.
- Host controls.
- Playback usage/permit renewal.
- Chat and reactions.
- Premium purchase simulation.
- Operator-only scenario controls.

For each contract include authentication, authorization, request, response, error, idempotency, ordering, and retry rules.

Define socket envelope fields, host epochs, sequence numbers, acknowledgements, reconnect behavior, and resynchronization.

Include examples for every public operation and error code.

### `11-playback-sync-vod-and-live.md`

Explain:

- Canonical timeline calculation.
- Clock-offset estimation.
- Network delay and uncertainty.
- Small-drift correction.
- Hard-seek thresholds.
- Late joining.
- Buffering and readiness.
- Autoplay restrictions.
- Host disconnection.
- Content switching.
- Reconnection.
- Live timestamps, DVR boundaries, and discontinuities.
- Media-end behavior.

Provide algorithms, examples, failure cases, and acceptance tests.

### `12-rolling-quota-and-concurrency.md`

Document the rolling-window calculation using interval overlap.

Include worked examples for:

- One party.
- Two concurrent parties.
- Unequal session durations.
- Sessions pausing or buffering.
- Old usage leaving the window.
- Near-exhaustion partial permits.
- Premium activation.
- Lost acknowledgements.
- Duplicate or reordered reports.
- Reservation expiry.
- Session crash.
- Quota-service partition.

Use atomic reservations to prevent concurrent overspending.

Explain the distinction between accounting correctness, cooperative browser enforcement, and production media enforcement. Do not promise tamper resistance from JavaScript timers.

### `13-chat-security-and-privacy.md`

Specify mandatory chat and reaction behavior:

- Membership checks.
- Payload bounds.
- Text escaping.
- Rate limiting.
- Retry deduplication.
- Room isolation.
- Expiration and deletion.
- Behavior during Redis or backend failure.

Keep advanced moderation outside agreed scope. Identify reporting/blocking as recommendations unless separately approved.

Include token handling, email privacy, log redaction, local operator restrictions, and abuse-related test cases.

### `14-observability-metrics-and-experiments.md`

Include:

- Event dictionary with names, schemas, producers, and deduplication keys.
- Business funnels.
- Content popularity measures.
- Conversion attribution windows.
- Incrementality/control-cohort design.
- Technical SLIs and alert thresholds.
- Trace and log correlation.
- Sampling.
- High-cardinality label restrictions.
- Data quality checks.
- Operator/demo traffic exclusion.
- Retention and anonymization.

Define which events require durable outbox delivery and which may be sampled or dropped.

### `15-capacity-cost-and-failure-analysis.md`

Show all calculations and assumptions:

- Ten million creations in 60 seconds.
- Two-times creation stress rate.
- Up to 990 million invitations.
- One billion connections.
- Host event fan-out.
- Heartbeat and permit renewal rates.
- Chat/reaction amplification.
- Storage and telemetry growth.
- Network bandwidth.
- CDN, DRM, identity, and email dependencies.

Clearly label estimates. Include overload priorities, reconnection storms, account hotspots, popular-content hotspots, and regional failures.

No local benchmark may be presented as proof of billion-user capacity.

### `16-test-data-and-media-fixtures.md`

Define deterministic synthetic fixtures:

- Premium hosts.
- Invited/uninvited accounts.
- Verified/unverified emails.
- Concurrent-party guest.
- Nearly exhausted and exhausted accounts.
- Full and invalid rosters.
- Used, unused, expired, paused, VOD, and live rooms.
- Boundary usage intervals.
- Duplicate and delayed event streams.

Specify sample-media provenance, generated media instructions, seed IDs, expected balances, reset behavior, and privacy-safe addresses.

### `17-test-catalog-and-traceability.md`

Provide a comprehensive case catalog with:

- Case ID.
- Requirement IDs.
- Setup.
- Actions.
- Expected UI behavior.
- Expected authoritative state.
- Expected events/metrics.
- Test layer.
- Automation command.

Cover normal, boundary, negative, race, recovery, security, retention, load, and browser-media cases.

Include property-based tests for lifecycle and quota invariants, real database race tests, browser tests, and explicit limits of the evidence.

Avoid claiming every imaginable failure is covered; document systematic coverage and residual risks.

### `18-implementation-plan.md`

Use the Superpowers implementation-plan format.

Organize independent, reviewable milestones for:

1. Workspace and supporting services.
2. Identity and invitation verification.
3. Party lifecycle and cooldown transactions.
4. Device leasing and host authority.
5. VOD synchronization.
6. Live synchronization.
7. Shared rolling quota.
8. Chat and reactions.
9. Conversion simulation and analytics.
10. Retention.
11. Operator controls.
12. Browser tests, failure scenarios, and demo preparation.

Every task specifies exact files, dependencies, interfaces, test examples, commands, expected outcomes, and completion criteria.

Do not leave unspecified functions, contradictory types, generic “handle edge cases” instructions, or invented passing test results.

### `19-local-setup-and-runbook.md`

Document:

- Docker installation prerequisite.
- Node/npm verification.
- Environment template.
- Containers and ports.
- Database migration and seeding.
- Media generation.
- Application startup.
- Test commands.
- Reset and cleanup.
- Port conflicts.
- Windows troubleshooting.
- Worker and dependency recovery.
- Safe handling of local-only credentials.

Reset operations must be restricted to named project resources.

### `20-demo-operator-and-fault-controls.md`

Define the operator panel and repeatable scenarios:

- Domain clock advance.
- Network latency.
- Host disconnect.
- Device transfer race.
- Quota exhaustion.
- Quota renewal failure.
- Redis failure.
- Backend restart.
- Retention-worker interruption.
- Party expiration.

Keep business time separate from media time. Show which faults are real dependency failures and which are simulated.

### `21-interviewer-demo-script.md`

Provide:

- A 12–15 minute walkthrough.
- A five-minute shortened version.
- Browser/profile layout.
- Exact seeded accounts.
- Exact clicks and expected outputs.
- Narration explaining tradeoffs.
- Live metrics to show.
- A cross-party quota demonstration.
- VOD and live examples.
- Privacy rejection.
- Host transfer and stale-host rejection.
- Expiry and chat deletion.
- Recovery fallback using saved evidence.
- Rehearsal checklist.
- Likely interviewer questions with evidence-based answers.

### `22-handoff-status-and-verification.md`

Record:

- Documentation completion.
- Implementation status.
- Requirement-to-task coverage.
- Requirement-to-test coverage.
- Actual commands run and results.
- Known limitations.
- Prerequisites awaiting completion.
- Next-agent starting instructions.
- Rules for updating decisions and documentation.
- Clear separation of planned, implemented, tested, and demonstrated behavior.

### `23-visible-conversation-transcript.md`

Preserve all visible user and assistant messages available from this discussion in chronological order, with speaker labels.

Do not reconstruct missing text as quotations. Mark unavailable or interrupted content. Exclude system/developer instructions and private internal reasoning.

Keep the transcript separate from the authoritative requirements so historical mistakes cannot override later decisions.

## Documentation verification

Before delivery:

- Check every confirmed user statement against the scope and requirements.
- Verify corrections supersede earlier conflicting proposals.
- Check all cross-links and IDs.
- Check API, schema, lifecycle, and test terminology for consistency.
- Verify every mandatory requirement has implementation and verification coverage.
- Check all time boundaries and concurrency examples.
- Check capacity arithmetic.
- Check local versus production claims.
- Mark assumptions and external constraints explicitly.
- Remove empty placeholders.
- Record that application tests have not run because this is a documentation-only delivery.
- Return links to the entry point, implementation plan, test catalog, and demo script.

## Required user input

No further product decisions are necessary to write this package.

Docker installation is required before the coding agent can execute the selected local stack. Real credentials, personal data, commercial media, and paid services are unnecessary for the planned sandbox demonstration.

</proposed_plan>

## 28 — User: execute documentation plan

Implement the plan.

## 29 — User: resume after interruption

try again now

The documentation-writing turn was intentionally interrupted after files 01–10 and the index had been saved. The preparing agent inspected the saved files and resumed from that point. No completed final delivery answer existed between messages 28 and 29.

## Progress commentary record

These are assistant user-facing progress messages from the visible discussion, collected here separately from the main turns. They describe work in progress, not additional product decisions.

1. “I’ll turn this into a concrete system design, including entitlement rules for premium-sponsored guests, synchronization, cross-device behavior, APIs, failure handling, and measurable launch metrics. I’m using the visualization skill to make the service and event flow easier to review.”
2. “I’m using the Superpowers workflow to pressure-test the NFR plan, with particular attention to unsupported scale assumptions, consistency/availability tradeoffs, and whether each target is measurable.”
3. “I’ll use Superpowers to turn the discussion into a handoff package covering product intent, requirements, design tradeoffs, tests, and an interviewer demo. I’ll first inspect the workspace. Plan Mode permits reading but prevents creating the Markdown files, so I’ll prepare their structure and contents for review here.”
4. “The workspace is empty apart from Git metadata, so there’s no existing app or documentation to preserve. I’m using the writing-plans skill to organize the handoff into separate product, architecture, implementation, testing, and demo documents.”
5. “I’ll distinguish the billion-session production target from what a laptop demo can prove. I also found a quota correction: concurrent sessions need atomic allowance reservations, rather than relying only on playback deadlines, to prevent them from spending the same remaining budget. The conversation record can preserve the visible discussion, but it won’t be an official full-history export.”
6. “The demo will use TypeScript, synthetic accounts, a local email inbox, and sample media. Node.js 24 is available, but Docker is missing and npm’s PowerShell launcher reports a permissions issue. I’ll specify `npm.cmd` for Windows commands; the remaining choice is whether the demo should require database installation.”
7. “I’ll create the documentation-only handoff now: requirements, architecture, contracts, implementation tasks, test cases, demo instructions, and the visible conversation record. I’ll check it for contradictions and broken links before handing it over.”
8. “I’m applying the Superpowers execution and verification guidance to this documentation handoff. I’ll distinguish confirmed requirements from design defaults, and flag what the browser demo cannot prove—especially tamper-resistant quota enforcement and billion-connection capacity.”
9. “The product rules, requirements, NFRs, and audit corrections are written. They now explicitly separate each party’s device lease from the account’s shared playback allowance, and serialize first-guest admission against unused-room cleanup. Next are the data model, API contracts, playback behavior, and quota algorithm.”
10. “I’ll check which files were saved before the interruption, then continue with the remaining documents and verification.”
11. “The playback, quota, security, metrics, and capacity documents are saved. They include worked examples and distinguish accounting guarantees from browser enforcement limits. I’m now writing the test catalog and implementation tasks so the next agent has concrete expected outcomes.”
12. “The implementation plan, test catalog, runbook, operator controls, and interview scripts are written. I’m preserving the visible discussion as a separate historical record, then checking links, requirement coverage, and contradictions. The transcript will retain earlier proposals without making them active requirements.”
13. “The first check found 24 nonempty handoff documents, no broken local links, 53 functional requirements, and a test mapping for every requirement. The catalog has 63 test cases. A final consistency review also found two details to tighten: secure handling of asynchronous invitation emails, and preventing two players from reusing the same device-session identity.”

Record cutoff: preparing this documentation and its mechanical verification. A platform-native export, if later provided by the owner, can be added as a separate artifact without claiming it was available here.
