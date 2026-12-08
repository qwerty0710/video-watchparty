# HTTP, WebSocket, and error contracts

Base `/api/v1`. JSON UTF-8, camelCase. Timestamp strings ISO-8601 UTC. Durations/positions integer milliseconds. UUIDs opaque. All examples describe future implementation, not existing endpoints.

## Shared types

```ts
type PartyStatus = 'ACTIVE_UNUSED' | 'ACTIVE_USED' | 'CANCELLED' | 'ENDED' | 'EXPIRED';
type PlaybackState = 'PAUSED' | 'PLAYING';
type HostMediaReport = {
  mediaSequence: number; observedSequence: number; contentId: string | null; contentRevision: number;
  readiness: 'READY' | 'BUFFERING' | 'LOADING' | 'ERROR';
  requestedState: PlaybackState; positionMs: number; programTime: string | null;
};
type PlaybackSnapshot = {
  partyId: string; contentId: string | null; contentRevision: number;
  hostEpoch: number; authorityVersion: number; sequence: number; state: PlaybackState;
  lastHostMediaSequence: number; hostReadiness: HostMediaReport['readiness'];
  anchorPositionMs: number; anchorProgramTime: string | null;
  anchoredAt: string; rate: number; reason: string | null;
  authorityValidUntil: string; partyExpiresAt: string; serverTime: string;
};
type DeviceLease = {
  partyId: string; accountId: string; deviceSessionId: string;
  epoch: number; connectionGeneration: number; validUntil: string;
};
type Permit = {
  reservationId: string; playbackSessionId: string; accountId: string; partyId: string;
  contentId: string; hostEpoch: number;
  deviceEpoch: number; connectionGeneration: number; contentRevision: number; reservedMs: number;
  notBefore: string; validUntil: string; token: string;
};
type PlaybackSession = {
  id: string; partyId: string; accountId: string; contentId: string;
  contentRevision: number; billingClass: 'PREMIUM' | 'SPONSORED';
  deviceEpoch: number; connectionGeneration: number; entitlementVersion: number;
  startedAt: string; endedAt: string | null;
};
type PlaybackIntervalInput = {
  requestId: string; ordinal: number; authorityVersion: number;
  deviceEpoch: number; connectionGeneration: number;
  intervals: Array<{ startAt: string; endAt: string; reservationId?: string }>;
  final: boolean;
};
type ErrorBody = { error: { code: string; message: string; retryable: boolean;
  requestId: string; retryAfterMs?: number; currentEpoch?: number } };
```

For active room admission return role, participant display names (not emails), device lease, snapshot, current quota summary, serverTime, and socket URL. Never return another user's quota or tokens.

## HTTP routes

| Method / route | Input | Output / policy |
|---|---|---|
| POST `/auth/email/start` | `{email, invitationToken?}` | 202 generic `{challengeId,expiresAt}`; Mailpit code, no private metadata |
| POST `/auth/email/verify` | `{challengeId,code}` | 200 `{account}` + session cookie; code consumed atomically |
| GET `/me` | Cookie | Account display/verified email/premium status only self |
| POST `/auth/logout` | CSRF-protected | Revoke session, 204 |
| POST `/parties` | `{inviteeEmails,initialContentId?}` + Idempotency-Key | 201 `{partyId,createdAt,expiresAt,status}`; creator transaction |
| GET `/parties/:id` | Cookie | Authorized minimal room metadata; outsider generic 404 |
| POST `/parties/:id/cancel` | `{expectedStatus}` + key | 200 terminal status + cooldown release boolean; creator only |
| POST `/parties/:id/end` | key | 200 terminal status; creator only, used cooldown preserved |
| POST `/invitations/redeem` | `{token}` + key | 200 `{partyId,invitationId}` after email match; no automatic media |
| POST `/parties/:id/invitations/:inviteId/reissue` | key | 202; same identity, rotate token, creator only |
| POST `/parties/:id/admissions` | `{deviceSessionId}` + key | 200 admission payload or 409 transfer required |
| POST `/parties/:id/device/transfer` | `{deviceSessionId,expectedEpoch}` + key | New lease; old fenced, host timeline paused if creator |
| POST `/parties/:id/leave` | `{deviceSessionId,deviceEpoch}` + key | 204; settle safe usage, release active lease only |
| GET `/parties/:id/snapshot` | Cookie/current lease | Snapshot + own lease; no stale role takeover |
| GET `/quota` | Cookie | `{limitMs,consumedMs,reservedMs,availableMs,windowStart,serverTime}` |
| POST `/playback-sessions` | `{partyId,deviceSessionId,deviceEpoch,connectionGeneration,contentRevision}` + key | Immutable server-resolved PlaybackSession for any viewer, including host/Premium guest; opening alone creates no watch time |
| POST `/playback-sessions/:id/intervals` | PlaybackIntervalInput | Common validated interval ingestion; sponsored intervals require reservationId, Premium intervals do not debit quota |
| POST `/parties/:id/permits` | `{requestId,playbackSessionId,deviceSessionId,deviceEpoch,connectionGeneration,contentRevision,requestedMs}` | Sponsored Permit with immutable content identity; current playing host required |
| POST `/permits/:id/settle` | PlaybackIntervalInput with original playbackSessionId/ordinal | Compatibility adapter into the same interval ingestion/dedupe; final closes this permit, not the whole viewing session |
| GET `/parties/:id/chat?before=&limit=` | Current membership | <=50 ordered messages; no expired data |
| POST `/demo/purchases` | `{idempotencyKey}` | Simulated success + entitlement version; demo only |
| GET `/health/live`, `/health/ready` | Local health probe | Liveness vs database readiness; no sensitive details |

Initial invitation link format: `/invite/<opaque-token>`. Browser must not leak token via referrer; set Referrer-Policy and remove token from history after safe redemption. No GET request mutates party membership/usedAt.

## WebSocket

Handshake `/ws?partyId=<id>` uses session cookie, exact allowed Origin, admitted device proof in first frame. Do not put session/invite tokens in query strings. Until authenticated/admitted, send no room events. Max frame 16KiB; unknown fields rejected for commands; server may add optional event fields compatibly.

```ts
type ClientEnvelope = {
  v: 1; type: string; requestId: string; partyId: string;
  deviceSessionId: string; deviceEpoch: number; connectionGeneration: number; payload: unknown;
};
type ServerEnvelope = {
  v: 1; type: string; eventId: string; partyId: string;
  serverTime: string; hostEpoch?: number; sequence?: number;
  payload: unknown;
};
```

| Client command | Payload | Server result |
|---|---|---|
| `lease.renew` | `{expectedEpoch,hostReport?:HostMediaReport}`; current host must include hostReport, guest must not | Private lease.renewed ack plus room-wide party.authority for accepted host renewal; readiness and canonical pause committed before extending authority |
| `host.media` | HostMediaReport from current host epoch | Immediate idempotent readiness/intent update; cannot itself extend lease; same report repeated on next renewal if frame/ack lost |
| `playback.command` | `{hostEpoch,contentRevision,action,mediaSequence?,positionMs?,contentId?}`; PLAY requires mediaSequence matching latest READY/PLAYING-intent report | command.ack + playback.snapshot after durable commit; READY alone never resumes |
| `chat.send` | `{clientMessageId,text}` | `chat.accepted` and `chat.message`; duplicate returns prior ID |
| `reaction.send` | `{emoji,clientReactionId}` | `reaction.batch`; best effort, not strict durable delivery |
| `clock.ping` | `{clientMonoMs}` | `clock.pong` with receipt/send server time |
| `snapshot.request` | `{lastEpoch,lastSequence}` | Current `playback.snapshot`, no history requirement |

Other events: `participant.changed`, `host.unavailable`, `host.transferred`, `device.replaced`, `quota.updated`, `quota.exhausted`, `party.expired`, `party.ended`, `service.degraded`, `command.error`. Events scoped to authorized party; quota notifications directed only to affected account sessions.

### Host-authority freshness and readiness protocol

`party.authority` carries a complete PlaybackSnapshot to **all admitted current devices**, including Premium viewers. Every accepted host renewal, readiness-induced pause, control, takeover, or lease expiry increments the party's durable `authorityVersion` and publishes its resulting snapshot after commit. A normal renewal changes authorityVersion/deadline even when playback sequence is unchanged. Host renews about every 1.5s; clients pause at the last accepted five-second deadline if no fresher authoritative update arrives. A socket ping, clock.pong, or private host acknowledgement never extends another device's authority.

Compare hostEpoch first and authorityVersion second. Within an epoch, accept a higher authorityVersion even with the same playback sequence; reject stale/regressing versions and snapshots with older canonical sequence. A complete newer snapshot repairs a lost PAUSE broadcast as well as a lost deadline update. Coalesce queued authority snapshots by newest version, not by playback sequence. Gateways cannot extend deadlines or synthesize renewals from transport liveness.

Every host renewal includes its complete latest HostMediaReport. mediaSequence increases on local readiness or intent change; identical repeats are allowed, but older reports or same-sequence/different-payload reports are rejected. Before extending the lease, the server atomically records readiness/intent and materializes PAUSED when readiness is not READY or requestedState is PAUSED. Use the validated reported host position/program time for the pause anchor. Missing/invalid hostReport cannot renew playing authority using previously cached READY state. Thus losing the immediate PAUSE/host.media still pauses on the next delivered renewal; losing all renewals reaches the previous lease cutoff. Recovery to READY leaves canonical state PAUSED until an explicit current-host PLAY referencing the latest ready mediaSequence. Lease lapse/takeover also stays paused until explicit PLAY.

observedSequence identifies the newest canonical timeline the host has applied. Advance mediaSequence when this reference changes too. A pre-seek report cannot replace a post-seek anchor: stale READY reports cannot renew PLAYING authority until the host resynchronizes; a safety-pausing stale report may pause the current canonical target but cannot apply its old position. Responses provide the latest snapshot for recovery. SEEK advances timeline sequence without changing content revision or measurement-session identity; live positions remain limited by DVR. If seeking causes buffering, guests pause and normal explicit host PLAY resumes after readiness. Skipped media distance never becomes viewed duration or quota charge.

Duplicate requestId replays return their original renewal result without extending authority a second time. These semantics are local correctness requirements; production fan-out capacity for the extra freshness updates must be benchmarked.

### Universal measurement and immutable attribution

Create PlaybackSession for every viewer. Server derives contentId, revision, billingClass and entitlement version; clients cannot choose attribution or request Premium classification. Common interval ingestion validates membership, recorded authority/playing bounds, device generation, server time and media advancement, then inserts one canonical interval and outbox event. Sponsored ingestion additionally validates/reserves/settles account quota in its transaction. Premium intervals have zero quota charge. No separate analytics-only client event substitutes for validated duration.

Use the same `(playbackSessionId, ordinal)` identity per interval for both routes. The top-level ordinal is the first interval's ordinal; intervals[i] uses ordinal+i, and ordinals never reset at a new permit inside the same session. Normalize adapter input to the same session/reservation/interval content before hashing. Exact retries return prior results; changed interval content at an existing ordinal conflicts. Reject overlapping ranges at different ordinals. A sponsored batch refers to one matching reservation. Retrying through both routes must not create duplicate intervals, charges or watch-hours events. Finalization is independently idempotent: final=true on the common route closes the session, while on the permit adapter it finalizes only that reservation. Final session close safely finalizes remaining original reservations as well.

Content change, entitlement-class change or device-generation change closes the old session at server cutover and opens a new immutable segment. Late authenticated reports may settle only the old session's original authorized time and identity; they cannot resume a fenced device. Resolve contentId through the original session/reservation, never the party's current content. This permits A's delayed settlement after a switch to B while preserving A attribution and rejecting post-cutover A time.

Session-open is read-or-create under the current party/member/device authority lock, not an unconstrained insert. Return the sole existing matching open segment for `(partyId,accountId)` even when concurrent requests use different idempotency keys. Partial uniqueness on endedAt=null enforces this in the database. Attribute changes close the old segment and open the new one atomically at one server timestamp; historical same-party/account segments cannot overlap and reports are clipped to their segment. This also prevents duplicate per-session permit chains. An account in another party still gets an independent segment and additive usage.

Playback command actions: `PLAY`, `PAUSE`, `SEEK`, `CHANGE_CONTENT`. Rate default 1; clients may locally adjust 0.95–1.05 only for synchronization. If command ack lost, retry same request ID, return original result, never double-seek/change revision. Dedupe key includes account, party, type, request ID.

## Errors and status codes

| HTTP | Code | Client action |
|---|---|---|
| 400 | `INVALID_INPUT` | Fix request; no retry loop |
| 401 | `AUTH_REQUIRED`, `CHALLENGE_INVALID` | Authenticate; generic challenge failure |
| 403 | `PREMIUM_REQUIRED`, `STALE_DEVICE`, `ALLOWANCE_EXHAUSTED` | Show state/action; do not bypass |
| 404 | `NOT_INVITED` / generic not found | No private details |
| 409 | `CREATION_COOLDOWN`, `DEVICE_IN_USE`, `STALE_HOST`, `STALE_REVISION`, `STALE_MEDIA_REPORT`, `IDEMPOTENCY_CONFLICT` | Reload/transfer or wait; return safe own deadlines |
| 410 | `PARTY_EXPIRED`, `PARTY_ENDED`, `INVITE_EXPIRED` | Stop room/media; outsiders still generic failure |
| 423 | `HOST_UNAVAILABLE`, `HOST_NOT_READY` | Wait paused; creator may take over or explicitly resume after readiness |
| 429 | `RATE_LIMITED`, `CAPACITY_LIMITED` | Honor retryAfter, randomized backoff |
| 503 | `AUTHORITY_UNAVAILABLE`, `QUOTA_UNAVAILABLE` | Bounded retry, fail closed at valid deadline |

## Quota totals and uncertainty

`consumedMs` is the enforced settled total (confirmed plus conservatively settled uncertain usage). `confirmedMs` and `uncertainMs` are its two non-overlapping components. `reservedMs` is unsettled encumbrance, not also consumed. `availableMs = max(0, limitMs - consumedMs - reservedMs)`. Return all components in `/quota` and operator state so a lost report is not disguised as confirmed watch time. Business watch-hours metrics use confirmed intervals; uncertainty is reported separately.

## Idempotency details

Persist mutation request hash/result reference transactionally. Keep keys at least 24h (room lifetime), <=30d identifiable retention; creator restriction records last at least seven days as needed. Two identical in-flight keys serialize; same key/different body conflicts. An expired duplicate does not revive authorization: return original reference with current terminal status, no new permit.

Use schema validation shared by backend and frontend types, but backend remains authoritative. Bound roster length, text, numeric positions, requestedMs, pagination, and content IDs. Error messages never echo raw token, SQL, secret, or another email address.
