# Deterministic fixtures and media

All identities synthetic, all email delivered to Mailpit, no real purchases. Stable semantic IDs below map to UUIDs deterministically using UUIDv5 namespace `watch-party-demo-v1`. Display names contain no real personal information. Default domain clock: `2026-12-07T12:00:00.000Z`.

## Accounts

| Alias | Email | Entitlement / purpose |
|---|---|---|
| hostA | `host.a@example.test` | Premium through clock+90d; main party host |
| hostB | `host.b@example.test` | Premium; second concurrent party |
| guestA | `guest.a@example.test` | Non-Premium, invited to both rooms |
| guestB | `guest.b@example.test` | Non-Premium, normal first join |
| nearLimit | `near.limit@example.test` | Non-Premium, 10s available in quota scenario |
| exhausted | `exhausted@example.test` | Non-Premium, 0 available |
| outsider | `outsider@example.test` | Verified, no invitation |
| pending | `pending@example.test` | Invited, email not verified |
| premiumGuest | `premium.guest@example.test` | Premium, quota exemption |
| full001–full099 | `full001@example.test` ... `full099@example.test` | 99 invited identities, full-capacity fixture |

Signup via verification creates an account only after challenge success. Tests can preseed identity state; visible interview flow must use Mailpit at least once rather than only operator impersonation.

## Party scenarios

Do not put every fixture under the same creator while ignoring cooldown. Each scenario resets its own isolated database/run namespace, or uses distinct generated Premium creators. Operator reset is explicit and revokes old sockets.

| Scenario | State | Expected use |
|---|---|---|
| `clean-start` | Synthetic accounts/catalog only, no party/cooldown | Visible interview creation from an eligible host |
| `welcome` | hostA unused fresh room, guestA/guestB/pending/premiumGuest invited | Email flow, first admission, VOD |
| `concurrent` | hostA room A, hostB room B, guestA invited to both | Separate timelines, additive shared quota |
| `near-quota` | guestA remaining 10s, two rooms paused ready | Exact shared depletion demo |
| `exhausted` | exhausted account has 24h usage in window | Chat without playback; upgrade |
| `capacity` | host plus 99 roster identities | Exact cap and invalid 100-invite attempt |
| `unused` | room never admitted guest | Cleanup frees eligibility |
| `used` | usedAt set, created 6d23h59m ago in historical fixture | Cooldown boundary without active 24h room |
| `expiry` | room created 23h59m50s ago | Advance 10s, deny access, delete chat |
| `rolling` | precisely timed old usage intervals | Partial restoration at window boundary |
| `live` | timestamped HLS selected | Delayed host, DVR, discontinuity |
| `steady-authority` | Current Premium host + Premium guest + sponsored guest, no commands for 60s | Independent authority-version refresh without false expiry |
| `lost-buffer-pause` | Same room, drop immediate PAUSE/host.media but keep renewal reports | Atomic readiness-induced pause despite healthy socket |
| `premium-metrics` | Premium host + Premium guest, zero sponsored usage | 120 viewer-seconds/60s group overlap with zero quota charge |
| `title-switch-late` | A and B sessions with recorded server cutover; A report withheld | Original A attribution after B starts; no post-cutover/duplicate charge |

The 7d cooldown test uses a historical ended room because an active 7d-old room would contradict the 24h lifetime.

## Quota interval construction

- Normal: zero historical usage.
- Near quota: 86,390,000ms usage spread across prior two days, ending before now; remaining exactly 10,000ms.
- Exhausted: 86,400,000ms across two prior days. Never construct a single 24h interval inside a 23h timeframe.
- Concurrent baseline: account no historical usage; play A 60s + B 60s → 120,000ms confirmed.
- Rolling boundary: interval `[T-30d-60s,T-30d+60s)`; current contribution 60,000ms. Add other valid intervals if testing a mostly exhausted budget.
- Duplicate settlement: same playbackSessionId/ordinal/range via session report and original reservation adapter; expect one interval and unchanged second total.
- Invalid settlement: out-of-reservation bounds, overlapping ordinal, wrong device epoch, future interval, wrong account.

Do not bypass real account quota lock to create near-zero state during active playback. Scenario seeding must first pause/revoke permits and increment demoRunId; fresh browser sessions then rejoin.

## Media

Generate three synthetic clips with FFmpeg (no external copyrighted video needed):

| ID | Kind | Specification |
|---|---|---|
| `sample-vod-1` | MP4/HLS VOD | 120s color/test pattern + sine audio, visible timer, 720p H.264/AAC |
| `sample-vod-2` | MP4/HLS VOD | 180s alternate test pattern/color, visible timer, same codecs |
| `sample-live-1` | Live HLS | Loop generated source, wall-clock program dates, 2s segments, 120s DVR |

Use FFmpeg's generated signals and document command, version, output hashes, and absence of third-party source media. If an optional supplied clip is used later, record author/source/license and playback rights. Do not rely on arbitrary remote sample URLs during a video-call demo.

Recommended generation command shape (to be wrapped by `npm.cmd run media:prepare`):

```text
ffmpeg -f lavfi -i testsrc2=size=1280x720:rate=30 -f lavfi -i sine=frequency=440:sample_rate=48000 -t 120 -c:v libx264 -pix_fmt yuv420p -c:a aac -movflags +faststart sample-vod-1.mp4
```

Live wrapper runs FFmpeg with `-re -stream_loop -1`, HLS 2s segments, list size 60, `delete_segments+program_date_time`, and a predictable local output directory. Serve correct MIME/CORS/cache behavior. Set manifest no-cache; segments immutable while present. Test actual playlist timestamps and seekable range.

## Measurement and seek fixtures

Each active viewer has a server-issued playbackSessionId with immutable contentId/revision/billing class, plus current device epoch/generation. Premium host/guest intervals have no reservation and charged_ms=0; sponsored intervals reference matching immutable reservations. Generate session-global consecutive interval ordinals, not per-permit reset. Retrying through both report endpoints reuses those ordinals. Mixed fixture: host60s + guest60s =>120 viewer-seconds, 60s overlap, 60s sponsored debit. All-Premium fixture: same metrics, zero debit.

Delayed-title fixture: guest A interval10s ends at cutover; B interval5s begins at cutover; deliver A after B. Per-account A=10s/B=5s, original content/class unchanged. Upgrade fixture: one title, sponsored30s +Premium30s with exact shared cutover; watch60s/debit30s. Seek fixture: play2s, jump forward60s, play2s, rewind, pause; expected actual consumption4s before any further playback, same title session, no charge for skipped distance. Delay a pre-seek host report and confirm observedSequence cannot restore the old anchor.

## Reproducibility record

Fixed random seed for generated users/races, explicit clock per test, isolated test database, namespace per run, no parallel destructive resets. Tests use named fixtures rather than magical arbitrary IDs. Evidence includes demoRunId, scenario, account aliases, expected balances, server epoch/sequence, and actual test output. Never record real email inboxes/credentials.
