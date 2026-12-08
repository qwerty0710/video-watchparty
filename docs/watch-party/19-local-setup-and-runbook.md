# Local setup and operations runbook

The active implementation uses Go gateway/core/worker services, one instance each. React/TypeScript runs in the browser and Node24 builds frontend assets. PostgreSQL17, Redis7.4, single-node KRaft Kafka, ClickHouse and Mailpit run in Compose. Container tags and digests were resolved from the public registry; see `compose.yaml` and `Dockerfile`.

## Prerequisites

Install and start Docker Desktop with Linux containers as the owner. Docker Desktop4.101.0 / Engine29.10.1 / Compose5.8.1 was subsequently installed and detected. See document22 for actual container results. Do not substitute SQLite, install Docker silently, alter Windows security policy or claim host installation from a manifest check.

```powershell
go version
node --version
npm.cmd --version
docker version
docker compose version
```

Portable Go1.27.4 is available at `.tools/go/bin/go.exe` in this workspace. Windows native race detection needs a compatible C compiler; the reproducible `checks` container includes one. Frontend commands use `npm.cmd` if the PowerShell wrapper is blocked.

## Configuration and startup

```powershell
powershell -File scripts/init-env.ps1
docker compose up --build -d
docker compose ps
powershell -File scripts/status.ps1
```

The environment initializer creates random `SECRET` and `OPERATOR_KEY` values and refuses to overwrite `.env`. Keep keys private. Compose's application environment defines `DATABASE_URL`, `REDIS_URL`, `CORE_ADDR`, `HTTP_ADDR`, `CORE_LISTEN_ADDR`, `CORE_HEALTH_ADDR`, `WORKER_HEALTH_ADDR`, `KAFKA_BROKERS`, `KAFKA_TOPIC`, `CLICKHOUSE_ADDR`, `SMTP_ADDR`, `APP_ORIGIN`, `DEMO_MODE`, `MEDIA_DIR` and `WEB_DIR`. Core migrations retry PostgreSQL startup. Worker retries dependencies and commits Kafka offsets only after durable sink effects.

Default browser origin is `http://localhost:8080`; use it consistently for cookies/Origin. Dashboard hosts may use127.0.0.1. Changing browser origin also requires `APP_ORIGIN` and a rebuild/restart as appropriate.

| Surface | Address / boundary |
|---|---|
| App, operator and product dashboard | `http://localhost:8080`; only gateway public application endpoint |
| Liveness/readiness | `/health/live`, `/health/ready` |
| Mailpit | `http://127.0.0.1:8025`; local inbox; syntactically valid recipient addresses stay inside Mailpit |
| ClickHouse HTTP | `http://127.0.0.1:8123`; local credentials `watchparty` / `local_only` |
| Core RPC/health, worker health/metrics | Private Compose network only, ports9090/9091/9092 |
| Gateway metrics | Private listener9094; public metrics remain operator protected |

The media service generates two synthetic H.264/AAC HLS assets and a running live source into a private named volume. Gateway alone serves authorized media. `ffmpeg-version.txt`, `media-sha256.txt` and live `generation.txt` record provenance. VOD first segment is `segment-00000.ts`; live numbering uses epoch time. Restarting media is a real timeline discontinuity and must trigger revision resynchronization. No Go/Node media backend or external copyrighted source is needed.

```powershell
docker compose up -d media
docker compose logs --tail 50 media
```

## Verification

```powershell
powershell -File scripts/check.ps1 -Mode unit
powershell -File scripts/check.ps1 -Mode race
powershell -File scripts/check.ps1 -Mode integration
powershell -File scripts/check.ps1 -Mode frontend
npx.cmd playwright install chromium
powershell -File scripts/check.ps1 -Mode browser
docker compose --profile load run --rm load run /load/health.js
```

Use `-Mode all` for the sequence. Docker `checks` targets `watch_party_test`; initial PostgreSQL setup creates it separately from `watch_party_demo`. Reused preexisting volumes may lack this test database; create only the named test database explicitly rather than deleting volumes. Integration tests refuse non-test database names. `RUN_WORKER_INTEGRATION=1` requires real Kafka/ClickHouse/Mailpit and fails on missing configuration. Run database suites serially (`go test -p 1`) if sharing one isolated database across packages. Never reset the interview dataset from tests.

For native PostgreSQL worker checks, set `TEST_DATABASE_URL` to an isolated database ending `_test`, then run `.tools/go/bin/go.exe test -p 1 -v ./internal/worker`. Omitting it reports explicit skips. Full delivery integration additionally needs `KAFKA_BROKERS`, `CLICKHOUSE_ADDR`, `SMTP_ADDR` and `RUN_WORKER_INTEGRATION=1`.

Authenticated reconnect load requires current synthetic sessions and device proofs; see `tests/load/README.md`. The health probe measures HTTP readiness only. Store machine resources, workload, latency/error distributions and correctness evidence; no production capacity has been measured.

## Optional operations dashboard

```powershell
docker compose --profile metrics up -d
```

Prometheus: `http://127.0.0.1:9095`. Grafana: `http://127.0.0.1:3000`, user `demo`, password from `OPERATOR_KEY`. A provisioned Watch Party dashboard shows scrape health and worker publication/consumption/retry counters. Both are loopback only; reporting/update checks are disabled. Metrics retain at most30d and avoid user/party labels. The React product dashboard explains canonical all-viewer measurements separately.

## Failure and recovery drills

```powershell
powershell -File scripts/fault.ps1 -Action stop -Service kafka
powershell -File scripts/status.ps1
powershell -File scripts/fault.ps1 -Action start -Service kafka
```

Use the same allowlisted script for postgres, redis, worker, clickhouse, media and mailpit. Stop/start are real dependency outages; pause/unpause affect the named container only. Never use global prune or kill unrelated processes.

| Failure | Expected consequence / recovery |
|---|---|
| PostgreSQL down | No new authority/quota grants; deadlines stop playback. Restart and retry the same logical keys. |
| Redis down | Transient fanout/presence degraded; PostgreSQL authority survives. Refresh full snapshots after recovery. |
| Kafka/worker down | Core outbox transactions persist. Resume publisher; consumer receipts dedupe replay. Delivery never admits members. |
| ClickHouse down | Analytics consumer retries committed offsets. Core and notification group remain independent. Query `FINAL` after recovery. |
| Mailpit down | Same logical notification retries with bounded backoff until original expiry. Secrets are destroyed on success/expiry. |
| Expiry worker down | Core access checks still deny expired data; deletion catches up in bounded batches. |
| Media down/restarted | Browser buffers/pauses; generation changes require authority revision/resync. Never count stalled media as confirmed viewing. |

Outbox invalid/private envelopes enter `outbox_failures` without logging payloads. Inspect only IDs/reasons, correct the producer and intentionally replay the same sanitized event ID after review. Do not fabricate successful delivery or restore expired events. Permanent invalid/decryption/header/SMTP5xx failures are recorded with bounded safe reasons in `notification_failures`, their ciphertext is wiped, and the receipt commits so later recipients continue. Transient SMTP failures retain the original payload and retry. Reissued invitations must match the queued notification version; obsolete links are discarded. SMTP acknowledgement followed by a process/DB failure can repeat an email with its stable Message-ID; email delivery is at least once. ClickHouse replacement and per-sink receipts handle the corresponding analytics retry window.

## Stop, reset and evidence

`docker compose stop` retains volumes. Scenario reset is explicit sandbox operator behavior, revokes active sessions and gets a new run ID. A destructive named-volume reset requires separate owner consent; do not execute `down -v` or broad data deletion as a troubleshooting shortcut. Preserve used-room cooldowns and uncertain quota until authority reconciles them.

Keep test output, Playwright reports, media hashes and sanitized screenshots/load summaries under ignored `artifacts/<runId>`. Exclude `.env`, cookies, invite links, raw emails, chat, database dumps and browser storage. Backups must exclude secrets/chat or have reviewed expiry/erasure; a row delete does not erase immutable backups. Update [the verification record](22-handoff-status-and-verification.md) with actual passes and skips.

## Review corrections and privacy deadlines

Terminal party ownership is anonymized and its playback state removed at30d after creation/collection. A party's opaque ID may remain while still-valid ledger foreign keys need it; terminal tombstones are deleted after those references expire. Platform account fixtures remain separate from feature-identifiable records. Migration009 makes the terminal creator reference nullable and forbids creator-less active rooms.

Worker maintenance syncs the current scenario generation/domain-clock offset to ClickHouse and explicitly deletes domain-expired analytics with a synchronous mutation; wall-clock TTL remains a backup. Unavailable ClickHouse marks readiness degraded and increments failures while PostgreSQL cleanup continues independently. This source path has an opt-in integration regression; its real ClickHouse execution is still pending Docker availability.

Operator entitlement changes emit `entitlement.changed`, with the actual Premium flag, and do not inflate purchase conversions. Quota fixture resets affect sponsored history only, preserving Premium measurement. Worker batch responses label counts `concurrent-inclusive`, since the background loop can complete changes during the manual request's measurement window.

For a per-user Docker installation in an already-open shell, refresh only that shell's PATH:

```powershell
$env:PATH="$env:LOCALAPPDATA\Programs\DockerDesktop\resources\bin;$env:PATH"
docker version
```

Frontend package scripts live at the repository root. Use `node --run typecheck`, `node --run test:unit`, `node --run build` and `node --run test:e2e`. `scripts/check.ps1 -Mode frontend` uses these commands and avoids a stale system npm launcher.
