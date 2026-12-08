# Playback synchronization: VOD and live

Depends on [state machines](08-state-machines-and-invariants.md), [contracts](10-http-websocket-and-error-contracts.md), and [quota](12-rolling-quota-and-concurrency.md).

## Server timeline

Host authority is the right to submit controls. The server owns canonical state. For VOD at server time `T`:

```text
target = anchorPositionMs                                      when PAUSED
target = anchorPositionMs + (T - anchoredAt) * rate             when PLAYING
target = clamp(target, 0, durationMs)
```

Whenever accepting play/pause/seek, first evaluate the previous anchor at command commit time, then write the new anchor/state and increment sequence. A seek explicitly replaces the anchor. A content switch increments contentRevision, sets position zero or valid live target, and pauses until host readiness and a play command. Events broadcast only after commit. HTTP retry and socket retry share command deduplication semantics.

Host SEEK is supported in paused and playing VOD; live seeking is bounded by the valid DVR range. It advances canonical sequence and moves everyone to the accepted target, but keeps the same title/revision/measurement segment. Readiness stalls still pause guests, followed by explicit current-host PLAY. HostMediaReport.observedSequence prevents late pre-seek positions from overwriting the new anchor. Actual elapsed playback before/after seeking counts; skipped or replayed timeline distance does not itself add/subtract allowance. Rewatching content consumes new actual playback seconds.

At host authority expiry, materialize a paused anchor at `min(now,authorityValidUntil)`, not at a later reconnect time. Thus a long disconnection cannot advance an unseen timeline.

Authority freshness is separately versioned: every accepted ~1.5s host renewal publishes a full `party.authority` snapshot with increasing authorityVersion, even with no playback command. All viewers, including Premium guests, replace their deadline from a newer authoritative version. Reject older epoch/version or regressing canonical state. Coalescing cannot discard freshness merely because sequence stayed unchanged. When the most recent deadline lapses, pause until a valid snapshot; neither clock pongs nor an open socket renew it.

## Client gate

Playback may advance only when all conditions hold:

1. Authenticated current party membership and device epoch.
2. Party not terminal/expired.
3. Host authority lease valid and host currently Premium.
4. Latest canonical state PLAYING and correct content revision loaded.
5. Player ready and browser permits autoplay/user interaction.
6. Premium viewer or current sponsored permit available.

The gate is evaluated on every controlling event, timer/deadline, visibility resume, and media state transition. Pause immediately when any gate fails. Do not treat a connected WebSocket as proof of current authority.

## Clock estimate

Use monotonic browser clocks to estimate elapsed durations. Ping server with client-send monotonic time; record client-receive time and server timestamp. Approximate offset using the midpoint. Keep a short sample set (last 8) and prefer lowest RTT samples; reject RTT >2s and expose clock uncertainty. Convert server deadline once to local monotonic deadline and refresh from later authoritative pings. Never trust browser wall-clock changes.

Domain time acceleration is for room/cooldown/quota retention; normal media and transport timers remain real-time. After operator time travel, pause rooms, revoke outstanding permits/leases through an explicit demo epoch change, reload snapshots, and resume only on command. No production endpoint supports this.

## Drift correction

Measure `drift = playerPosition - target` once per second for ready playing media:

| Absolute drift | Action |
|---|---|
| <=250ms | Return rate to 1; no seek |
| >250ms and <=2s | Use 0.95 when ahead, 1.05 when behind; return to 1 near target |
| >2s | Seek to valid target, then rate 1 |
| Target unavailable | Pause/resync, show reason; never loop rapid invalid seeks |

Client corrections do not issue host commands. Guest keyboard/player seeks are intercepted or corrected. Measure drift after seek completion rather than declaring success immediately. Hide controls that imply independent guest timeline control while retaining volume, captions, and accessibility actions.

## Late join and reconnect

Fetch admission + snapshot, load media, estimate clock, recompute current target at readiness, seek, acquire permit if sponsored, then play. Do not seek to a stale position captured before a multi-second media load. If autoplay is denied, show “Start playback”; click repeats synchronization, not a new independent session.

On reconnect verify cookie/account, party lifetime, lease epoch, and entitlement. If old device was replaced, show transfer action. If current device still owns lease, fetch current snapshot and discard buffered commands. Sequence gaps trigger snapshot; messages from older epoch/revision are ignored. Do not replay every historical play/pause event.

## Buffering and visibility

- Guest buffering affects that guest only. Stop confirming playback usage while video does not advance. When ready, jump to current host position.
- Host buffering immediately emits a monotone HostMediaReport and PAUSE, then repeats the same latest BUFFERING/readiness state on every lease renewal. Server records readiness and canonical PAUSED atomically before renewing authority, and broadcasts the complete paused authority snapshot. If PAUSE/host.media is lost but renewals arrive, the next renewal still pauses everyone. If all reports/renewals are lost, the previous five-second lease expires. A healthy connection alone cannot keep a stalled host's party PLAYING. READY recovery never auto-resumes: explicit current-host PLAY must name the latest READY/PLAYING-intent mediaSequence.
- Background-tab throttling can delay JavaScript; on visibility return validate deadlines before resuming. Document inability to make a universal timer guarantee for suspended/modified browsers.
- Avoid reporting `timeupdate` deltas as watch duration: seek distance and playback-rate changes distort them. Use validated real-time playback intervals with media advancement checks.

## Viewing measurement across all entitlements

Every Premium host, Premium guest and sponsored guest opens a server-bound PlaybackSession for the current immutable title/revision/billing class. A common reporter emits validated advancing intervals (<=5s batches locally and flush on pause/switch/leave), not `timeupdate` seek distance. Premium batches record watch time without quota; sponsored batches bind a reservation and settle through the same idempotent ingestion service. Never run independent quota and analytics interval producers for the same batch.

On title switch, close old session at server cutover and create the next one. On Premium upgrade, close the sponsored segment and create a Premium segment even if title stays the same. Late reports retain original title/class, are clipped to original authorization and cutover, and cannot overlap the succeeding same-party segment. Confirmed counts drive popularity/group viewing; uncertain usage is separate.

## Content end and media errors

At duration boundary set paused reason CONTENT_ENDED. Room remains active until original expiry. Host can choose another title. A broken URL or unsupported codec gives a visible media error; chat continues. Retry bounded (1, 2, 4 seconds, then manual retry), and do not burn confirmed allowance while buffering. Source URLs come only from catalog.

## Live timeline

Use HLS with `EXT-X-PROGRAM-DATE-TIME` and a rolling DVR window. Map player's presentation time to shared program timestamp; host command specifies that timestamp. Device-specific segment sequence numbers are not a cross-device time base.

Example: common live edge is 12:00:00Z and host is at 11:59:40Z. Guests follow 11:59:40Z, not “go live.” If host pauses for 30 seconds, guests remain there only while that point remains in DVR. When unavailable, clamp to earliest valid timestamp, pause with `LIVE_POSITION_UNAVAILABLE`, and require host resync. Do not silently let each guest choose a different edge.

Feed restart/discontinuity may invalidate mapping. Increase content revision, refresh manifest, and require a new common anchor. Show “Resynchronizing live feed” rather than treating a restarted timestamp as valid old content. A network live window may differ slightly by client; use intersection of supported valid range or controlled host-authority resync.

## Media production and limitations

Generate short synthetic VOD using FFmpeg test patterns/audio; loop source into a timestamped HLS live playlist with a 120-second DVR window. Use Shaka Player for the approved VOD/live HLS browser implementation; native behavior is accepted only where verified. Media licensing/provenance belongs in fixtures. No real streaming-platform assets or logos required.

Local manifest/sample URLs are not protected against deliberate copying. The demo demonstrates authorized app behavior. Production needs bounded signed manifests/segments, media-session enforcement, and DRM/license policy consistent with quota/host/device revocation.

## Verification

Automate TC-PLAY-001 through TC-PLAY-007, TC-HOST-005/006, TC-OBS-002–005 and TC-LIVE-001/002. Capture host/guest positions, accepted epoch/sequence/authorityVersion, readiness exclusions, and convergence time. Test 60s healthy playback without controls, lost buffering PAUSE with successful renewals, stale same-sequence freshness updates, Premium/mixed watch time, delayed title settlement, autoplay denial, 500ms latency and media outage. An automated socket test alone does not prove video synchronization.
