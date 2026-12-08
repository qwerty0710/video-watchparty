# Local load evidence

`health.js` measures readiness HTTP only. It is not a room or video capacity test.

`reconnect.js` opens authenticated sockets with real pre-admitted synthetic identities. Supply `LOAD_IDENTITIES` as JSON containing one `{cookie,partyId,deviceSessionId,deviceEpoch,connectionGeneration}` per VU, and the exact `APP_ORIGIN`. Never commit these values. Device proofs must be current; this test deliberately fails on missing admission or absent snapshots.

Run after healthy Compose startup:

```powershell
docker compose --profile load run --rm load run /load/health.js
docker compose --profile load run --rm -e LOAD_IDENTITIES -e VUS=5 -e DURATION=30s load
```

Record machine resources, active rooms/viewers, media readiness, scenario, duration, p50/p95 snapshot latency, error rate, outbox lag and quota correctness. Keep sanitized results under `artifacts/`. No measured results are present yet. Raising VUs without distinct admitted devices tests fencing, not capacity. This script does not claim decoded video, quota contention or production capacity; browser and quota tests provide separate evidence.
