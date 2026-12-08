# Watch Party: start here

**Status:** Go application implemented; see document22 for verified results and remaining production boundaries. **Prepared:** 2026-12-07. **Audience:** the owner, a new coding agent, reviewers, and interviewers.

A Premium user privately invites up to 99 other people to a 24-hour, host-controlled viewing room. Non-Premium accounts can consume 24 playback hours across all parties in a rolling 30-day window. The product measures group-viewing interest, content popularity, and eventual Premium conversion.

## Reading order

1. Read [intent](01-original-intent-and-product-context.md), [scope](02-confirmed-scope-and-glossary.md), and [decisions](03-decisions-assumptions-and-open-constraints.md).
   For an architecture-first overview with reasons for each component, read [the high-level design](24-high-level-design-and-justification.md).
2. Read [functional requirements](04-functional-requirements.md), [NFRs](05-non-functional-requirements.md), and [audit corrections](06-audit-findings-and-corrections.md).
3. Read [architecture](07-architecture-and-trust-boundaries.md), [state machines](08-state-machines-and-invariants.md), [data model](09-data-model-and-retention.md), and [contracts](10-http-websocket-and-error-contracts.md).
4. Implement using [the implementation plan](18-implementation-plan.md), consulting the playback, quota, and social specifications.
5. Verify with [fixtures](16-test-data-and-media-fixtures.md) and [the test catalog](17-test-catalog-and-traceability.md).
6. Rehearse using [the demo script](21-interviewer-demo-script.md).

## Complete document map

Architecture: [HLD preview](diagrams/watch-party-high-level.png) · [editable HLD](diagrams/watch-party-high-level.excalidraw). Data flow: [preview](diagrams/watch-party-data-flow.png) · [editable diagram](diagrams/watch-party-data-flow.excalidraw) · [flow and recovery details](30-data-flow-and-recovery.md). Orange callouts C1-C12 map to the choices in document 24. Native shapes and connectors can be edited in Excalidraw.

| Document | Purpose |
|---|---|
| [01 Original intent](01-original-intent-and-product-context.md) | Business motivation, actors, success, non-goals |
| [02 Scope and glossary](02-confirmed-scope-and-glossary.md) | Authoritative product boundaries and language |
| [03 Decision register](03-decisions-assumptions-and-open-constraints.md) | Confirmed decisions, defaults, external constraints |
| [04 Functional requirements](04-functional-requirements.md) | Numbered behaviors and acceptance conditions |
| [05 Non-functional requirements](05-non-functional-requirements.md) | Consistency, availability, latency, recovery, privacy |
| [06 Audit](06-audit-findings-and-corrections.md) | Findings, corrected assumptions, rejected proposals |
| [07 Architecture](07-architecture-and-trust-boundaries.md) | Components, ownership, trust, failure model |
| [08 State machines](08-state-machines-and-invariants.md) | Transitions, invariants, transactional races |
| [09 Data model](09-data-model-and-retention.md) | Persistence, constraints, retention |
| [10 Contracts](10-http-websocket-and-error-contracts.md) | HTTP, WebSocket, errors, ordering |
| [11 Playback](11-playback-sync-vod-and-live.md) | VOD/live synchronization and media behavior |
| [12 Quota](12-rolling-quota-and-concurrency.md) | Concurrent reservations and rolling accounting |
| [13 Social/security](13-chat-security-and-privacy.md) | Chat, reactions, access, input protection |
| [14 Observability](14-observability-metrics-and-experiments.md) | Events, metrics, experiments, alerts |
| [15 Capacity](15-capacity-cost-and-failure-analysis.md) | Production calculations and load assumptions |
| [16 Fixtures](16-test-data-and-media-fixtures.md) | Synthetic accounts, balances, media |
| [17 Tests](17-test-catalog-and-traceability.md) | Boundary, race, recovery, browser, load cases |
| [18 Implementation](18-implementation-plan.md) | Work units, paths, interfaces, test commands |
| [19 Operations](19-local-setup-and-runbook.md) | Windows/Docker setup and runbook |
| [20 Operator controls](20-demo-operator-and-fault-controls.md) | Fault injection, time travel, scenario orchestration |
| [21 Interview demo](21-interviewer-demo-script.md) | Full/short walkthroughs, narration, fallback |
| [22 Handoff/evidence](22-handoff-status-and-verification.md) | Current evidence, limitations, next-agent checklist |
| [23 Conversation](23-visible-conversation-transcript.md) | Visible discussion record; historical, not normative |
| [24 High-level design](24-high-level-design-and-justification.md) | Service diagram, component/technology rationale, consistency, flows, alternatives and scale tradeoffs |
| [25 Review corrections](25-design-review-corrections.md) | Guest freshness, readiness-coupled renewals, universal viewing metrics, immutable attribution, host seek and regression acceptance |
| [26 Frameworks and stack](26-technology-stack-and-frameworks.md) | Selected libraries, alternatives, ownership, version policy, testing and optional observability profile |
| [27 Flow clarifications](27-flow-clarifications-and-support-extensibility.md) | Outbox plus queued delivery, personal sharing, future support restoration, rolling-window example, clocks and DVR |
| [28 Framework/module decisions](28-framework-decisions-and-module-design.md) | Framework rationale, module ownership, SOLID and current recovery boundaries |
| [30 Data flow and recovery](30-data-flow-and-recovery.md) | Editable DFD, transactional/media paths, sink retries and guarded analytics reads |

Framework and source-module decisions for the approved Go implementation: [28 Framework decisions and modular design](28-framework-decisions-and-module-design.md).

## Precedence

Explicit later user decisions outrank earlier suggestions. Documents 02–05 define the accepted behavior; document 03 distinguishes user decisions from implementation defaults. Documents 07–18 explain how to realize them; document 24 provides the high-level architectural rationale. The archived production reference does not add dependencies or replicas to the approved local implementation. The transcript is historical and includes superseded proposals. Never implement an old proposal solely because it occurs in the transcript.

Use requirement IDs `FR-*`, `NFR-*`, decision IDs `D-*`, finding IDs `A-*`, and test IDs `TC-*`. Keep their mapping current when code changes. An assumption is not evidence of user approval; it is an explicit implementation default that can be reviewed.

## Environment and execution boundary

- Working directory: `C:\Users\Adithya\OneDrive\Desktop\JioHotstar-2`.
- Initial repository: only `.git`, no commits, no application, no existing instructions or tests found.
- Observed Node.js: `v24.13.1`; npm: `11.8.0`.
- Docker and Compose were not available on PATH at inspection. The user selected **install Docker** rather than switching storage technologies.
- PowerShell's `npm.ps1` reported a profile/path permission issue while returning a version. Use `npm.cmd` in the implementation runbook and verify it before installation.
- The approved plan supersedes the earlier Node backend selection: Go gateway/core/worker, React/TypeScript browser, PostgreSQL/Redis/Kafka/ClickHouse/Mailpit, sample VOD and generated live HLS.
- The original delivery was documentation-only. Implementation is now authorized; current results and remaining prerequisites are recorded in document 22. External deployment and real email/billing integration remain outside scope.

## Definition of handoff completeness

Another agent can identify every active rule, its source, owning subsystem, failure behavior, test, and demo path. Production aspirations must be labeled separately from local measured evidence. Missing commercial integrations must be declared rather than faked.

