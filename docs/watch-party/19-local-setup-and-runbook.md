# Local setup and operations runbook

**Current status:** commands below are the required interface for the future implementation. No `package.json`, Compose file, or application exists in the documentation-only delivery. The coding agent must implement and verify the commands before claiming they work.

## Prerequisites and initial checks

Windows development machine, Node.js 24, npm, Docker Desktop with Compose and Linux containers, current Chrome/Edge. Allow approximately 16GB RAM for comfortable local use. User selected Docker installation; do not silently substitute SQLite or hosted databases.

Observed on 2026-12-07: Node v24.13.1, npm 11.8.0; Docker not on PATH; npm PowerShell wrapper emitted a permissions warning. Prefer:

```powershell
node --version
npm.cmd --version
docker version
docker compose version
```

Docker Desktop installation/virtualization/restart is performed by the owner if needed. Confirm Docker engine is running, not merely CLI installed. If Windows policy blocks `npm.ps1`, use `npm.cmd` instead of weakening execution policy globally. Do not change machine security settings automatically.

## Configuration contract

Create `.env.example` during implementation with these keys; `.env` ignored. Values below are local examples, not production secrets.

```dotenv
NODE_ENV=development
API_HOST=127.0.0.1
API_PORT=3001
WEB_ORIGIN=http://127.0.0.1:5173
DATABASE_URL=postgresql://watchparty:local_only@127.0.0.1:5432/watch_party_demo
TEST_DATABASE_URL=postgresql://watchparty:local_only@127.0.0.1:5433/watch_party_test
REDIS_URL=redis://127.0.0.1:6379
TEST_REDIS_URL=redis://127.0.0.1:6380
SMTP_HOST=127.0.0.1
SMTP_PORT=1025
EMAIL_FROM=watch-party@example.test
DEMO_MODE=true
MEDIA_ROOT=./media/generated
```

Generate `SESSION_SECRET`, `INVITE_EMAIL_HMAC_KEY`, `EMAIL_ENCRYPTION_KEY`, `PERMIT_SIGNING_KEY`, `DEMO_OPERATOR_KEY` locally with cryptographic randomness (>=32 bytes), do not paste real credentials into docs. Script `npm.cmd run env:init` must refuse overwriting an existing `.env` and populate only missing local development configuration. Bind Docker ports to 127.0.0.1.

## Startup after app implementation

```powershell
npm.cmd ci
npm.cmd run env:init
docker compose -p watch-party-demo -f infra/compose.yaml up -d
npm.cmd run db:migrate
npm.cmd run media:prepare
npm.cmd run seed
npm.cmd run dev
```

Separate terminal for live feed:

```powershell
npm.cmd run media:live
```

Expected surfaces:

| Surface | Address / expectation |
|---|---|
| Web | `http://127.0.0.1:5173` — SANDBOX app |
| API liveness | `http://127.0.0.1:3001/api/v1/health/live` — process status |
| API readiness | `http://127.0.0.1:3001/api/v1/health/ready` — DB authority available |
| Operator | `/demo/operator` — local key required |
| Metrics/product dashboard | `/demo/dashboard` — local-only sandbox data |
| Mailpit | `http://127.0.0.1:8025` — synthetic invitation/verification emails |

Use consistent `127.0.0.1` rather than mixing `localhost`; cookies and Origin checks otherwise differ. Vite proxies `/api`, `/ws`, and media paths as configured.

## Test commands

```powershell
docker compose -p watch-party-test -f infra/compose.test.yaml up -d
npm.cmd run db:migrate:test
npm.cmd run typecheck
npm.cmd run test:unit
npm.cmd run test:integration
npm.cmd run test:e2e
npm.cmd run test:load:smoke
```

Playwright browser installation is part of coding setup (`npx.cmd playwright install chromium`) and requires download access. Record actual versions. E2E config starts test app against test DB, with a separate fixed port and exclusive dataset ownership. Do not let test resets run against the interview demo database. k6 runtime can be a pinned Docker image invoked by the npm wrapper, with documented host access from containers.

## Safe reset and stop

`npm.cmd run demo:reset -- --scenario welcome --confirm-demo-reset` must verify demo mode, database name, expected project marker, and explicit target. It revokes current demo sessions/leases, clears only project-owned demo data and generated artifacts, seeds a new demoRunId, and returns login/scenario instructions. Do not use recursive shell deletion of the repository, home, OneDrive, or unresolved environment paths.

Use `docker compose -p watch-party-demo -f infra/compose.yaml stop` to retain local volumes. A named-volume destructive reset must be separately labeled, target this exact Compose project, and require explicit reset flag; never issue global Docker prune. Stop live FFmpeg via its managed process handle, not a system-wide process kill.

## Troubleshooting

| Symptom | Read-only check | Safe response |
|---|---|---|
| Docker command missing | `Get-Command docker -ErrorAction SilentlyContinue` | Owner installs/reopens terminal; no SQLite substitution |
| Engine unavailable | `docker info` | Start Docker Desktop; inspect virtualization prompt manually |
| Port busy | `Get-NetTCPConnection -LocalPort 5173 -ErrorAction SilentlyContinue` | Identify process; select documented local alternate, don't kill unrelated app |
| DB unhealthy | `docker compose -p watch-party-demo -f infra/compose.yaml ps` | Check DSN/database/container logs, do not reset data first |
| Email absent | Mailpit UI + outbox lag | Resume email worker/retry; same invitation identity |
| Autoplay blocked | Browser readiness state | Click Start playback; resync, no quota charge during wait |
| Live black screen | Manifest presence, program dates, FFmpeg running | Start media process; validate codec and CORS; choose VOD fallback |
| Guest paused | UI reason + epoch/deadline | Distinguish host absent, quota, buffer, expired, replaced device |
| Divergent position | Snapshot/clock uncertainty/media readiness | Reload snapshot, inspect drift correction; no guest authority override |
| Stale dashboard | Outbox lag/consumer health | Replay idempotently; do not fabricate events |

## Dependency recovery drills

Stop only the named Redis service via Compose, observe degraded fan-out, then start it and force snapshots. Stop PostgreSQL, observe no new grants/commands after deadlines; restart and retry same idempotency keys. Pause only outbox worker through operator failpoint, then resume and inspect dedupe/lag. Record outage duration and affected operations.

## Evidence handling

Store run configuration, test output, Playwright report, sanitized screenshots, load summary, and media hashes under ignored `artifacts/<runId>`. Export only sanitized evidence the owner chooses. Do not commit secrets, database dumps, raw browser storage, or personal data. Update [status](22-handoff-status-and-verification.md) with real results.
