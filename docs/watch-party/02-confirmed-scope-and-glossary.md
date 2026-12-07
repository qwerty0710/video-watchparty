# Confirmed scope and glossary

## Authoritative scope

| Area | Rule | Source |
|---|---|---|
| Creator | Premium account only | User original intent and clarification |
| Privacy | Preselected members; no public discovery/open enrollment | User correction after initial FRs |
| Size | Host + at most 99 invited accounts = 100 people | User explicit confirmation |
| Invite identity | Email supplied in advance; login/signup verifies email | User clarification |
| Link | Valid only until original room expiration; forwarded token cannot grant outsider access | User requirement + identity-bound design |
| Lifetime | `expiresAt = createdAt + 24h`, not first guest/playback | User explicit confirmation |
| Used | First successful guest admission marks used | User explicit confirmation |
| Cooldown | Rolling 7 days anchored at creation | User explicit confirmation |
| Replacement | Unused room can be cleaned up before creating a replacement | User explicit confirmation |
| Used deletion | Does not undo cooldown | Necessary documented lifecycle default |
| Host | Premium creator, one authoritative device per room | User explicit requirement |
| Host loss | Guests pause; creator may transfer to another logged-in device | User clarification |
| Control | Host selects content, play/pause/seek and live position | User requirement |
| Device limit | One active device for the same account in each party | User final cross-party clarification |
| Cross-party | Same account can watch different rooms simultaneously | User explicit final clarification |
| Quota | Non-Premium account: 24 content-playback hours during rolling 30 days | User explicit requirement |
| Concurrent use | Additive across parties/devices; no extra budget per party/device | User explicit requirement |
| VOD/live | Both supported; guests follow host, not necessarily live edge | User requirement |
| Content changes | Allowed within same room; any locally eligible content initially | User requirement |
| Chat | Mandatory; discarded at room expiry | User clarification |
| Reactions | Emoji reactions supported | Original request; included in accepted plan |
| Conversion UI | Quiet top banner, no mandatory purchase | User clarification |
| Retention | 30 days for user-identifiable analytics | User explicit requirement |
| Scale | 10M concurrent creators/rooms, up to 1B participants; release spikes | User requirement and accepted audit interpretation |
| Deliverable | Documentation now, local web demo coded by another agent | User final direction |

## Selected implementation defaults

These are explicit defaults, not direct quotations from the owner. See [decisions](03-decisions-assumptions-and-open-constraints.md).

- Freeze roster at creation. No adding/replacing invitees in v1. Reissue a token only for the same identity before expiry.
- A guest admission counts as use even if playback is subsequently blocked by quota/autoplay.
- A verified invited account already Premium can join without quota debit.
- Paused/buffering/disconnected time does not count as confirmed playback. Reservations temporarily encumber allowance until reconciled.
- Cancel/delete a used room ends access but preserves its eligibility history until the seven-day period ends.
- An expired unused room must complete logical cleanup before creator eligibility is released; cleanup is atomic and idempotent.
- Host transfer is explicit and stays paused until an authorized play command. No automatic election of an invitee.
- One creator account may occupy different party roles subject to creation limits and one device per party. No new global active-device ban.
- On verified Premium entitlement loss, pause sponsorship. Room remains until original expiry; restoring entitlement permits resumption.
- Advanced reporting, blocking, moderation, host removal of guests, and ownership transfer are not implemented in v1. Chat still has basic input and traffic safety.
- No offline playback, guest-controlled seeks, public browsing, anonymous viewing, or invitation resale.

## Time and identity definitions

| Term | Definition |
|---|---|
| Account | Authenticated platform identity, stable independent of browser/device |
| Invited identity | Canonical verified email matched to a frozen room invitation |
| Device session | Server-issued, browser-instance identifier bound to account and lease; not a reliable physical-device fingerprint |
| Party | One isolated roster, timeline, host authority, chat, and expiration |
| Host | Creator account acting through its current party-specific device lease |
| Admission | Successful authorized entry into room state; distinct from playback start |
| Used room | Room with non-null immutable first-guest-admitted timestamp |
| Active device | Session whose lease and fencing epoch are current; stale TCP connections do not imply authority |
| Content playback | Real wall duration of decoded/advancing content, independent of playback speed; no ads in the sandbox |
| Rolling day | 24 elapsed UTC hours; not a local calendar date |
| Cooldown | Half-open restriction `[createdAt, createdAt + 7d)` unless unused cleanup releases it |
| Rolling quota window | Usage overlap with `(T - 30d, T]`; interval duration rather than event count |
| Reservation | Exclusive, durable encumbrance of allowance for an identified playback interval/session |
| Expiration | Access cutoff at `now >= expiresAt`, regardless of cleanup worker timing |
| Cleanup | Logical release/deletion of eligible data followed by retryable physical removal |
| Live offset | Delay from a common media timestamp/live edge, not a device-specific sequence index |

## Isolation boundaries

Rooms do not share membership, control, chat, timeline, or device leases. They necessarily share platform services and account identity. A non-Premium account's quota is shared across rooms. Creator eligibility is also account-scoped. This is compatible with the user's statement that parties are individual things.

## Deliberate local limits

The demo has synthetic purchases, email delivered only to Mailpit, sample media without commercial DRM, and one local backend authority. It demonstrates correctness and failure semantics, not billion-connection throughput or production tamper resistance.
