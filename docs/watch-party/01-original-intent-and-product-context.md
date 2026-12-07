# Original intent and product context

Read alongside [scope](02-confirmed-scope-and-glossary.md) and [the decision register](03-decisions-assumptions-and-open-constraints.md).

## Original request

The owner is designing a video-streaming feature normally available to Premium users: a synchronized social viewing room that supports invitations, VOD, live streams, late joining, shareable links, chat/reactions, metrics, and consistent behavior across devices. The distinctive requirement is that a Premium user can sponsor non-Premium viewers for a capped viewing allowance.

The discussion intentionally clarified requirements before coding. The deliverable evolved into a documentation package and a future local application the owner can explain and demonstrate to an interviewer on a video call. The coding work will be offloaded to another agent.

## Business hypothesis

Existing Premium viewers can bring friends interested in shared viewing and similar content onto the platform. The platform can observe content preferences, group-viewing demand, and subsequent Premium conversion. The owner initially rejected aggressive purchase prompting, then accepted a quiet banner at the top of the guest experience. A purchase is optional; reaching quota must not force checkout or repeatedly interrupt chat.

The system must distinguish:

- Acquisition: invite open → verified signup/sign-in → admitted account.
- Activation: admitted account → playback ready → meaningful viewing.
- Engagement: repeated participation, watch time, social interaction, content selection.
- Conversion: later Premium purchase, both attributed association and experimental lift.
- Operational quality: whether technical failures prevented these steps.

## Actors

| Actor | Need |
|---|---|
| Premium creator/host | Create a private room, select friends, control content, transfer their host device |
| Non-Premium invitee | Verify invited identity, watch within allowance, chat, react, switch device explicitly |
| Premium invitee | Join privately without sponsored quota consumption |
| Signed-out visitor | Authenticate the invited email without seeing private room information first |
| Platform operator | Diagnose correctness, failures, load, retention, and metrics |
| Interviewer | See actual behavior and understand tradeoffs without needing paid accounts or infrastructure |
| Next coding agent | Implement from explicit requirements and reproducible tests |

## Main journeys

1. Premium host creates a room and selects invited email identities.
2. An invitation arrives in the sandbox email inbox; a visitor opens it.
3. The visitor signs in or signs up and verifies the invited email.
4. Admission binds that account to the invitation. The first admitted guest marks the room used.
5. The guest receives the authoritative snapshot and joins the host's position, including late joins.
6. Chat and reactions continue while the host changes content or playback state.
7. Host loss pauses guests; the creator explicitly takes over on another device.
8. A non-Premium guest in multiple parties consumes one shared additive quota.
9. Quota exhaustion stops sponsored media, preserves room/chat access, and leaves the banner available.
10. Room expiration removes access and chat. Time-indexed usage remains for its rolling window; identifiable analytics expires after 30 days.

## Success criteria

The demo must show actual video playback, authorization rejection, host authority fencing, independent room state, additive cross-party usage, rolling quota restoration, chat, live synchronization, expiration, and inspectable metrics. Automated tests must cover less convenient races and failures that do not fit into the live walkthrough.

Production success means the feature creates incremental qualified viewing and Premium conversion at acceptable reliability and cost. Raw watch time or clicks alone are not proof of incremental revenue. A sample/demo purchase is an event simulation, not a real billing integration.

## Scope discipline

Do not turn this into a public social network, recommendation engine, billing platform, full chat-moderation platform, or video transcoding business. Integrate with the platform's eventual identity, media, entitlement, and purchase systems through documented boundaries. The local implementation uses substitutes to demonstrate behavior.

Future possibilities discussed: exclude commercially sensitive/popular content, charge to reset creation eligibility, add moderation, and evolve deployment to production scale. These are future policy hooks, not a requirement to build those products now.
