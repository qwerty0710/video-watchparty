# HTTP, WebSocket, and error contracts

Base `/api/v1`. JSON UTF-8, camelCase. Timestamp strings ISO-8601 UTC. Durations/positions integer milliseconds. UUIDs opaque. All examples describe future implementation, not existing endpoints.

## Shared types

```ts
type PartyStatus = 'ACTIVE_UNUSED' | 'ACTIVE_USED' | 'CANCELLED' | 'ENDED' | 'EXPIRED';
type PlaybackState = 'PAUSED' | 'PLAYING';
type PlaybackSnapshot = {
  partyId: string; contentId: string | null; contentRevision: number;
  hostEpoch: number; sequence: number; state: PlaybackState;
  anchorPositionMs: number; anchorProgramTime: string | null;
  anchoredAt: string; rate: number; reason: string | null;
  authorityValidUntil: string; partyExpiresAt: string; serverTime: string;
};
type DeviceLease = {
  partyId: string; accountId: string; deviceSessionId: string;
  epoch: number; connectionGeneration: number; validUntil: string;
};
type Permit = {
  reservationId: string; accountId: string; partyId: string;
  deviceEpoch: number; connectionGeneration: number; contentRevision: number; reservedMs: number;
  notBefore: string; validUntil: string; token: string;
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
| POST `/parties/:id/permits` | `{requestId,deviceSessionId,deviceEpoch,connectionGeneration,contentRevision,requestedMs}` | Permit or denial; current playing host required |
| POST `/permits/:id/settle` | `{requestId,deviceEpoch,connectionGeneration,ordinal,intervals:[{startAt,endAt}],final}` | `{settledMs,releasedMs,pendingMs}` idempotent |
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
| `lease.renew` | `{expectedEpoch}` | `lease.renewed` with deadline; host confirms authority |
| `playback.command` | `{hostEpoch,contentRevision,action,positionMs?,contentId?}` | `command.ack` + `playback.snapshot` after durable commit |
| `chat.send` | `{clientMessageId,text}` | `chat.accepted` and `chat.message`; duplicate returns prior ID |
| `reaction.send` | `{emoji,clientReactionId}` | `reaction.batch`; best effort, not strict durable delivery |
| `clock.ping` | `{clientMonoMs}` | `clock.pong` with receipt/send server time |
| `snapshot.request` | `{lastEpoch,lastSequence}` | Current `playback.snapshot`, no history requirement |

Other events: `participant.changed`, `host.unavailable`, `host.transferred`, `device.replaced`, `quota.updated`, `quota.exhausted`, `party.expired`, `party.ended`, `service.degraded`, `command.error`. Events scoped to authorized party; quota notifications directed only to affected account sessions.

Playback command actions: `PLAY`, `PAUSE`, `SEEK`, `CHANGE_CONTENT`. Rate default 1; clients may locally adjust 0.95–1.05 only for synchronization. If command ack lost, retry same request ID, return original result, never double-seek/change revision. Dedupe key includes account, party, type, request ID.

## Errors and status codes

| HTTP | Code | Client action |
|---|---|---|
| 400 | `INVALID_INPUT` | Fix request; no retry loop |
| 401 | `AUTH_REQUIRED`, `CHALLENGE_INVALID` | Authenticate; generic challenge failure |
| 403 | `PREMIUM_REQUIRED`, `STALE_DEVICE`, `ALLOWANCE_EXHAUSTED` | Show state/action; do not bypass |
| 404 | `NOT_INVITED` / generic not found | No private details |
| 409 | `CREATION_COOLDOWN`, `DEVICE_IN_USE`, `STALE_HOST`, `STALE_REVISION`, `IDEMPOTENCY_CONFLICT` | Reload/transfer or wait; return safe own deadlines |
| 410 | `PARTY_EXPIRED`, `PARTY_ENDED`, `INVITE_EXPIRED` | Stop room/media; outsiders still generic failure |
| 423 | `HOST_UNAVAILABLE` | Wait paused; creator may take over |
| 429 | `RATE_LIMITED`, `CAPACITY_LIMITED` | Honor retryAfter, randomized backoff |
| 503 | `AUTHORITY_UNAVAILABLE`, `QUOTA_UNAVAILABLE` | Bounded retry, fail closed at valid deadline |

## Quota totals and uncertainty

`consumedMs` is the enforced settled total (confirmed plus conservatively settled uncertain usage). `confirmedMs` and `uncertainMs` are its two non-overlapping components. `reservedMs` is unsettled encumbrance, not also consumed. `availableMs = max(0, limitMs - consumedMs - reservedMs)`. Return all components in `/quota` and operator state so a lost report is not disguised as confirmed watch time. Business watch-hours metrics use confirmed intervals; uncertainty is reported separately.

## Idempotency details

Persist mutation request hash/result reference transactionally. Keep keys at least 24h (room lifetime), <=30d identifiable retention; creator restriction records last at least seven days as needed. Two identical in-flight keys serialize; same key/different body conflicts. An expired duplicate does not revive authorization: return original reference with current terminal status, no new permit.

Use schema validation shared by backend and frontend types, but backend remains authoritative. Bound roster length, text, numeric positions, requestedMs, pagination, and content IDs. Error messages never echo raw token, SQL, secret, or another email address.
