# Data flow, recovery and delivery semantics

Updated 2026-12-08. This expands the implemented [high-level design and choices C1-C12](24-high-level-design-and-justification.md). Logical subprocesses below remain inside the same three Go processes.

[PNG diagram](diagrams/watch-party-data-flow.png) · [SVG diagram](diagrams/watch-party-data-flow.svg) · [Editable Excalidraw](diagrams/watch-party-data-flow.excalidraw)

![Watch Party data flow](diagrams/watch-party-data-flow.png)

## A. Transactional control and viewing reports

1. Browser sends authenticated HTTP/JSON or WebSocket input to the gateway. An invitation link enables redemption only by the authorized identity; a room ID alone cannot manufacture membership.
2. Gateway bounds input, enforces the applicable Origin/connection proof and forwards selected headers plus unchanged JSON through private gRPC.
3. Core validates identity, membership, expiry, host/device generations and the operation's preconditions. Party/account rules execute against one PostgreSQL transaction boundary.
4. A successful mutation commits authoritative rows, relevant immutable measurement/ledger changes and event intent together. A failed transaction cannot produce an accepted broadcast.
5. Core returns the accepted snapshot/event. Gateway delivers it to clients through its bounded hub and Redis fan-out. Missing transient messages are repaired by snapshots or chat history.
6. Every viewer reports bounded validated intervals. Premium and sponsored intervals share canonical session/ordinal dedupe. Only the sponsored subset calls quota debit; retries and late reports cannot switch historical title or billing class.

Admission, viewing permission, actual measured viewing and email delivery are distinct facts. A share link is usable independently of worker delivery; receipt of email cannot set the room's first-admission usedAt.

## B. Host playback, media and guest recovery

```mermaid
sequenceDiagram
    participant H as Host browser
    participant G as Gateway
    participant C as Core
    participant P as PostgreSQL
    participant V as Guest browser
    H->>G: Control or renewal + latest host media report
    G->>C: Private gRPC; current device/epoch/generation
    C->>P: Validate and commit canonical authority
    P-->>C: Commit
    C-->>G: Accepted snapshot with authorityVersion
    G-->>V: WS authority / canonical host program time
    V->>G: Protected HLS request
    G->>C: Authorize current media request
    C-->>G: Bounded authorization or denial
    G-->>V: Permitted manifest/segment from shared volume
    opt Guest buffering or local DVR mapping is stale
        V->>V: Bounded retry, manifest reload, seek to host time
    end
```

The host remains the only author of the shared timeline and live generation. Guest recovery sends no host.media or playback.command. It reloads media within the existing Shaka player and aims at the accepted host program timestamp. A lagging guest does not make the host pause, seek or renew a different epoch. If no current permitted host target can be decoded, the guest waits/retries locally; it cannot invent a different shared target.

A host refresh fences the old host connection while preserving guests' current playback segments. Explicit device/host transfer is a different operation and fences old-epoch sessions. At VOD completion, media position is bounded by catalog duration so encoder padding cannot invalidate final readiness reports. Host renewals continue, allowing chat and another title within the room's remaining lifetime.

Authority renewal is independent of command sequence. Guests accept newer authorityVersion values even when the playback command did not change. Membership, lease, host entitlement, media readiness, expiry and quota/Premium checks still gate playback. Host loss reaches the recorded authority deadline; local media recovery cannot extend it.

## C. Durable queue and sink effects

```mermaid
flowchart LR
    TX[Core SQL transaction] --> DB[(State and ledger)]
    TX --> O[(Outbox plus separate encrypted delivery intent)]
    O --> PUB[Worker publisher]
    PUB -->|stable event ID; Kafka ack before completion| K[Kafka KRaft]
    K --> N[Worker notification consumer]
    K --> A[Worker analytics consumer]
    N --> R[(PostgreSQL receipts / expiry / generation)]
    A --> R
    N -->|private SMTP payload| M[Mailpit]
    A -->|sanitized event| CH[(ClickHouse)]
```

Publisher, notification consumer and analytics consumer are responsibilities inside the one worker, not new deployments. Kafka publication can replay after a crash between acknowledgement and outbox completion. Consumers preserve the original event ID, occurrence time, expiry and scenario generation, then recheck the applicable reset/expiry fence before effects.

Per-sink receipts prevent one completed sink from suppressing another sink's retry. ClickHouse replay handling uses event replacement/FINAL and canonical correction selection. These mechanisms do not form an atomic transaction across PostgreSQL and ClickHouse. SMTP can accept a message immediately before the worker crashes; retry may send another email with the same logical Message-ID. The system does not promise globally exactly-once email.

Notification secrets remain in encrypted short-lived SQL payloads. Sanitized analytics exclude raw email, invite tokens and chat bodies. Analytics lag cannot grant or revoke playback; request/media gates remain authoritative.

## D. Dashboard query and scenario controls

The operator read path is:

```text
Browser -> GET /api/v1/demo/operator/analytics on gateway
        -> guarded core handler
        -> private worker:9092/analytics
        -> ClickHouse query + PostgreSQL pipeline status
        <- aggregate-only report through core and gateway
```

Core applies demo-mode, operator-key, loopback and Origin checks; worker authenticates the private request again. ProductAnalytics uses TanStack Query polling and Recharts. It shows actual confirmed viewing, Premium/sponsored splits, content popularity, distinct-account group overlap, sponsored debit, simulated purchases, UTC-day totals and delivery lag. It does not invent missing funnel/session-start events or infer causal purchase attribution.

Queries filter the current scenario generation, original expiry and occurrence time. Limits are 100,000 canonical intervals, two million scanned rows, 128 MiB ClickHouse query memory, five seconds per ClickHouse query and eight seconds per worker request, plus a concurrent-read guard. Exceeding a limit returns a visible error rather than partial totals.

ServiceScenarios invokes existing allowlisted sandbox operations. Fault state and restore controls are explicit; destructive fixture runs require consent. Buttons do not execute shell or Docker commands, launch a production load run, or turn an API acknowledgement into a passed correctness test.

## Ownership and verification

| Boundary | What remains authoritative |
|---|---|
| Browser -> gateway | Browser state and supplied timestamps are untrusted; core validates. |
| Gateway -> core | Gateway routes, core decides; no direct gateway SQL authority. |
| Core -> PostgreSQL | Transactions, constraints and locks decide races and spending. |
| Gateway -> Redis | Ephemeral accepted-event delivery, repaired from authoritative state. |
| Worker -> Kafka / sinks | Durable retries and independent receipts; no admission/playback authority. |
| Dashboard -> ClickHouse | Eventual product facts and bounded aggregation, not the current permission ledger. |

See [framework/module ownership and SOLID](28-framework-decisions-and-module-design.md) and [verification evidence](22-handoff-status-and-verification.md). The diagrams describe the implementation; they do not establish production throughput. Re-render using `node scripts/render-architecture.mjs`.

