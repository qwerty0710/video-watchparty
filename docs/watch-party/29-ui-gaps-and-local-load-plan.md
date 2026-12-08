# Remaining web features and local capacity work

Goal: complete verified gaps in the approved handoff without altering the single-instance deployment or resetting the owner's running sandbox.

Authority: approved requirements04, contracts10, analytics14, capacity15, implementation18 and the user's instruction to continue implementation. User selected local profiling/stress, not external staging or paid infrastructure. Existing requirements are the design approval; no new product policy is introduced.

- [ ] Creator management: authenticated own-party list, owner-only fixed invitation roster, link reissue and guarded unused cancellation. Existing authorization/idempotency remains authoritative. Separate core management module and React components; negative privacy/cooldown tests plus real browser flow.
- [x] Product dashboard: key-protected aggregate ClickHouse read through worker/core, viewing duration including Premium, title popularity, actual group overlap and labeled sandbox conversions. Show pipeline delay/unavailable state; no fabricated data. Separate query/aggregation/UI modules, real sink fixtures and browser assertions.
- [ ] Local load harness: isolated Compose project on8081/8026/8124, separate volumes and state. Reproducible provisioning with synthetic authorized identities, staged creation/admission/sockets/control/quota/replay workloads, per-stage summaries and resource samples. Bound default stages and preserve correctness thresholds. No production-scale certification from a laptop.
- [ ] Verify targeted tests first, then Go race/integration, frontend and new browser cases; run bounded local stress and save observed results. Update active handoff and framework decisions with exact coverage/limitations.

Privacy: no roster/email/token exposure outside its creator/session or Mailpit; operator dashboard aggregates contain no raw identity. No secrets committed to load artifacts. No Git commits/pushes or external resources.

Workspace: continue on existing feature branch and preserve all existing modifications, documentation and diagrams. Testing uses a separate local deployment; it is not a replica or failover arrangement.


## Analytics and corner-case delivery

The product-dashboard item is implemented. Four reversible service-fault cards and four consent-gated boundary-fixture cards are implemented in the operator UI. Framework choices, module boundaries and query limits are recorded in document 28; operating steps are in document 20. Product data is read from ClickHouse, with PostgreSQL used only for delivery diagnostics.

Verified behavior includes corrected/replayed interval accounting, generation/expiry isolation, Premium viewing with zero debit, distinct-account overlap, UTC-midnight conservation, purchase idempotency, protected read access, visible errors/recovery and real browser playback. A cold worker restart can spend approximately 40 seconds in Kafka consumer rebalance; pending events remain visible and recover afterward. Browser delivery checks allow 60 seconds for this startup case.

Creator-management UI and expanded local stress testing remain separate unfinished items. The pending creator-management browser spec is not included in the analytics-only browser command.


Exact-email Premium controls are also delivered after the reported alias/email mismatch. Their browser regression and final core race suite passed; details and evidence are in document 22. Main app data was preserved while deploying the fixes.
