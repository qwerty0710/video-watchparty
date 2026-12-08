# Production capacity, cost, and failure analysis

**Status:** planning arithmetic. No billion-user load test has run. The owner chose to retain the extreme target after the audit. Local demonstration and design feasibility must not be conflated.

## Workload envelope

| Quantity | Calculation | Interpretation |
|---|---|---|
| Create storm | 10,000,000 / 60 =166,666.67/s | Chosen arrival assumption, not specified physical simultaneity |
| 2x stress | 333,333.34/s | Synthetic overload/headroom target |
| Invitations | 10M ×99 =990M | Identity roster entries, not necessarily 990M distinct people |
| Naive roster writes | 990M/60 =16.5M entries/s | Batched storage reduces request overhead, not total bytes |
| Full room occupancy | 10M ×100 =1B | Connections/session participants; distinct accounts can be lower |
| Max sponsored guest sessions | 10M ×99 =990M | Host is Premium; some guests also Premium |
| 5s permit renewals | 990M/5 =198M/s (round upper estimate 200M/s) | Plus settlements and account lock contention |
| 15s alternative | 990M/15 =66M/s | Lower rate, different latency/enforcement tradeoff |
| Host renewal at 1.5s | 10M/1.5 ≈6.67M/s | Lease traffic separate from timeline commands |
| Guest authority delivery at 1.5s | 6.67M renewals/s ×99 ≈660M deliveries/s | Local full-snapshot renewal protocol is additional traffic even with zero playback commands |
| All-viewer interval reporting at 5s | 1B/5 =200M reports/s | Includes Premium hosts/guests; sponsored settlement already part of this reporting path, do not count it twice |
| Guest lease at 10s | 990M/10 =99M/s | Avoid a durable write for every gateway heartbeat in evolved design |
| 1B socket ping at 30s | ≈33.33M/s | Transport liveness can be gateway-local |
| 1B metadata heartbeat at 1KB/30s | ≈33.33GB/s one way | Excludes TLS, headers, replication, ack |

Do not treat one billion as unique new accounts, invite opens, or always-sponsored viewers. Model party occupancy, Premium mix, same-account concurrency, and time zones independently.

Five-second grants are a maximum local slice, not a guaranteed five-second renewal cadence. Early renewal, host-deadline clipping and clock uncertainty can make actual reserve traffic higher than the nominal 198M/s. Independent authorityVersion updates close the healthy-host false-expiry gap but add substantial fan-out: at 300 bytes/snapshot, 660M deliveries/s is about 198GB/s payload before protocol/replication. Production must benchmark latest-version coalescing, gateway delegation and authority proof distribution without inventing future deadlines or dropping canonical pause state. The local protocol is not a production capacity claim.

## Illustrative event amplification

Assume one accepted host command per party per 30s: 333,333 commands/s. Fan-out to 99 guests yields ~33M deliveries/s. This is a scenario, not measured behavior. Snapshot every 5s would produce 198M guest deliveries/s even without user commands, so prefer event-driven anchors with client extrapolation and lower-frequency recovery snapshots.

If 1% of 1B participants send one chat/minute: ~166,667 accepted messages/s and up to 16.5M deliveries/s in full rooms. Reactions can be much burstier during sports; batch/coalesce. Always distinguish ingress from fan-out delivery rate.

## Rough storage/bandwidth examples

At 200 bytes of roster identity metadata, 990M identities is ~198GB raw, before indexes/encryption/replication. At 2KB per room, 10M rooms is ~20GB raw. Neither estimate includes chat, sessions, outbox, history, or replicas. Do not optimize for request count and ignore storage amplification.

At 2Mbps video and 1B viewers, media delivery is 2Pbps (~250TB/s) before overhead. This belongs to the existing CDN/media platform and may dominate feasibility/cost. Watch Party control-plane scaling cannot establish that the media platform supports it.

If every 5s session interval becomes a 200-byte event, 198M/s is ~39.6GB/s raw telemetry and ~3.42PB/day. Aggregate/batch validated usage, avoid exporting every internal permit as an independent analytic event at this target, and preserve only required audit fidelity. The local schema illustrates correctness, not a production storage plan at this rate.

## Partition strategy

- Party authority: hash partyId into cells; one ordered timeline and roster per party.
- Account quota/eligibility: hash accountId into fenced owner groups; no shared single global counter.
- Connections: gateways partition sockets and maintain party subscriptions.
- Analytics: salt popular content keys, aggregate hierarchically, remove salt downstream.
- Notifications: queue by provider/region and enforce provider quotas; delivery can lag creation.
- Media: cache manifests/segments appropriately; pre-warm origin/CDN for known premieres.

A single popular title should touch many party/account shards. One unusually concurrent account can still be a hot quota key; rate-limit and process on its owner without weakening consistency. No finite infrastructure supports an unbounded number of simultaneous sessions for one account; production admission controls must publish capacity rejections without silently inventing a product-wide one-party rule.

## Availability/cost tradeoffs

Strong quota consistency prevents overspending but makes new playback unavailable when the account owner lacks quorum. Longer disjoint reservations improve partition tolerance and reduce request rate, at the cost of temporarily encumbered budget and revocation precision. Short host leases detect failure faster but increase renewal load and false pauses under jitter. These are explicit tuning decisions, not contradictions to hide.

Regional RPO 0 with synchronous quorum costs latency/availability during inter-region failures. An asynchronously replicated account balance is not safe for automatic independent spending. Use fenced migration/ownership or accept denied starts until authority recovers.

## Load profiles to implement

1. Smoke: 10 rooms ×10 socket participants, 60s, real DB, simulated playback settlements.
2. Full room: 100 accounts, 1 host, chat burst, transfer, reconnect; no requirement for 100 video decoders.
3. Create burst: configurable 1k local attempts ramped over 10s; publish hardware/latency/results. Distributed production script accepts 10M/60s externally.
4. Join storm: 25%, 50%, 100% invited guests over five minutes; auth/DRM represented separately where real adapters absent.
5. Account contention: many parties for one account near quota limit; prove no negative/duplicate spend.
6. Reconnect: drop one gateway/cohort, randomized reconnect, snapshot catch-up.
7. Dependency: stop Redis/PostgreSQL/outbox worker independently; verify deadlines and backlog behavior.
8. Soak: 24h real elapsed production-oriented test; accelerated clock is not equivalent to memory-leak/connection soak.

## Reporting rules

Every result includes commit/version, hardware, process topology, Docker limits, dataset size, rate schedule, successful/failed/rejected operations, p50/p95/p99, memory/CPU, and what was simulated. Preserve failed runs. Never extrapolate linearly from one laptop to prove a billion-connection SLO.
