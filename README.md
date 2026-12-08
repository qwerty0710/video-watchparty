# Private Watch Party local demo

Three Go services run one instance each: gateway (HTTP/WebSocket and protected media), core (PostgreSQL authority), and worker (outbox/Kafka, Mailpit, ClickHouse and cleanup). React/TypeScript and Shaka Player provide the browser; Node is build tooling only.

Read the [specification index](docs/watch-party/README.md), [framework decisions](docs/watch-party/28-framework-decisions-and-module-design.md), and [local runbook](docs/watch-party/19-local-setup-and-runbook.md).

```powershell
powershell -File scripts/init-env.ps1
docker compose up --build -d
docker compose --profile metrics up -d
```

Open `http://localhost:8080`; Mailpit is at `http://127.0.0.1:8025`. Docker Desktop with Linux containers must be installed and running. The media container generates synthetic HLS VOD/live streams without an external provider.

```powershell
powershell -File scripts/check.ps1 -Mode unit
powershell -File scripts/check.ps1 -Mode integration
powershell -File scripts/check.ps1 -Mode frontend
powershell -File scripts/check.ps1 -Mode browser
```

See the [verification record](docs/watch-party/22-handoff-status-and-verification.md) for actual passes, skips and remaining work. The record distinguishes real database/broker/browser verification from outstanding capacity work. One local service instance provides no automatic failover or evidence of the production capacity target. No deployment or Git commit is included.


Open [the operator dashboard](http://localhost:8080/operator) and enter the local OPERATOR_KEY from .env. Product analytics shows ClickHouse-backed viewing, content popularity, group overlap, sponsored debit, simulated purchases and delivery backlog. Service corner cases provides Simulate / Restore service buttons for host traffic loss, quota failures, media errors and paused outbox delivery, plus four reset-gated boundary fixtures. Fixture resets clear demo data and revoke sessions.

To run only the new browser scenarios against a separate local validation environment:

```powershell
docker compose -p watch-party-validation -f compose.yaml -f compose.validation.yaml up --build -d
$env:PLAYWRIGHT_BASE_URL='http://localhost:8081'
# Set OPERATOR_KEY in this shell to the local .env value.
node node_modules/@playwright/test/cli.js test tests/e2e/analytics-scenarios.spec.ts
```

The test resets only the selected sandbox. Use 8081 for automated fixture testing and 8080 for your manual demo. Analytics is deliberately bounded to 100,000 canonical intervals; this dashboard does not certify production capacity.
