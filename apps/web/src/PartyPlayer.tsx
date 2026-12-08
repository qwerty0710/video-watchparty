import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
} from "react";
import shaka from "shaka-player";
import { LiveCatchup } from "./live-catchup";
import { Maximize, Play, Volume2, VolumeX } from "lucide-react";
import {
  gateReason,
  livePosition,
  measuredElapsed,
  mediaPositionMs,
  notBeforeMs,
  renewableMediaError,
  mediaUrl,
  targetPosition,
  type HostReport,
  type Lease,
  type MonoClock,
  type Permit,
  type Session,
  type Snapshot,
} from "./domain";
import { Button } from "./ui";
export type PlayerHandle = {
  report: () => HostReport;
  intent: (state: "PLAYING" | "PAUSED") => HostReport;
  position: () => number;
  programTime: (positionMs?: number) => string | null;
};
type Props = {
  snapshot: Snapshot;
  lease: Lease;
  session: Session | null;
  permit: Permit | null;
  getPermit: (when?: number) => Permit | null;
  clock: MonoClock;
  host: boolean;
  live: boolean;
  durationMs?: number;
  terminal: boolean;
  onReport: (r: HostReport) => void;
  onInterval: (start: number, end: number, reservationId?: string) => void;
  onEnded: () => void;
};
export const PartyPlayer = forwardRef<PlayerHandle, Props>(
  function PartyPlayer(props, ref) {
    const video = useRef<HTMLVideoElement>(null);
    const engine = useRef<shaka.Player | null>(null);
    const renewableFailure = useRef(false);
    const latest = useRef(props);
    latest.current = props;
    const [ready, setReady] = useState(false);
    const readyRef = useRef(false);
    const mediaLoaded = useRef(false);
    const loadingMedia = useRef(false);
    const liveRecovery = useRef(false);
    const liveCatchup = useRef(new LiveCatchup());
    const reloadLive = useRef<(() => Promise<void>) | null>(null);
    const [reason, setReason] = useState("Preparing your player");
    const [mediaError, setMediaError] = useState("");
    const [blocked, setBlocked] = useState(false);
    const [muted, setMuted] = useState(true);
    const [retry, setRetry] = useState(0);
    const report = useRef<HostReport>({
      mediaSequence: 0,
      observedSequence: props.snapshot.sequence,
      contentId: props.snapshot.contentId,
      contentRevision: props.snapshot.contentRevision,
      readiness: "LOADING",
      requestedState: "PAUSED",
      positionMs: 0,
      programTime: null,
    });
    const programTime = (positionMs?: number) => {
      if (positionMs !== undefined) {
        const start = engine.current?.getPresentationStartTimeAsDate();
        return start
          ? new Date(start.getTime() + positionMs).toISOString()
          : null;
      }
      return engine.current?.getPlayheadTimeAsDate()?.toISOString() || null;
    };
    const updateReport = (
      readiness: HostReport["readiness"],
      intent = report.current.requestedState,
    ) => {
      const p = latest.current;
      const base = {
        observedSequence: p.snapshot.sequence,
        contentId: p.snapshot.contentId,
        contentRevision: p.snapshot.contentRevision,
        readiness,
        requestedState: intent,
      };
      const positionMs = mediaPositionMs(video.current?.currentTime || 0, p.live ? undefined : p.durationMs);
      const movedLiveHost = p.host && p.live && p.snapshot.state === "PLAYING" && readiness === "READY"
        && Math.abs(positionMs - report.current.positionMs) >= 1000;
      if (
        movedLiveHost || Object.entries(base).some(
          ([k, v]) => report.current[k as keyof HostReport] !== v,
        )
      ) {
        report.current = {
          ...base,
          mediaSequence: report.current.mediaSequence + 1,
          positionMs,
          programTime: programTime(),
        };
        if (p.host) p.onReport(report.current);
      }
      return report.current;
    };
    const requestGuestCatchup = () => {
      const p = latest.current;
      if (p.host || !p.live || loadingMedia.current || !reloadLive.current || gateReason({
        snapshot: p.snapshot, nowMs: p.clock.now(), session: !!p.session,
        device: !p.terminal, ready: true, premium: p.session?.billingClass === "PREMIUM",
        permit: p.getPermit(), deviceUntil: p.lease.validUntil, terminal: p.terminal,
      }) !== null || !liveCatchup.current.request(performance.now())) return;
      liveRecovery.current = true;
      mediaLoaded.current = false;
      readyRef.current = false;
      setReady(false);
      setMediaError("");
      setReason("Catching up to the host…");
      void reloadLive.current();
    };
    useEffect(() => {
      liveCatchup.current.reset();
      liveRecovery.current = false;
    }, [props.session?.id, props.snapshot.contentRevision]);
    useImperativeHandle(
      ref,
      () => ({
        report: () => updateReport(report.current.readiness),
        intent: (state) => updateReport(report.current.readiness, state),
        position: () => mediaPositionMs(video.current?.currentTime || 0, latest.current.live ? undefined : latest.current.durationMs),
        programTime,
      }),
      [],
    );
    useEffect(() => {
      updateReport(report.current.readiness);
    }, [props.snapshot.sequence, props.snapshot.contentRevision]);
    useEffect(() => {
      if (
        renewableFailure.current &&
        props.snapshot.state === "PLAYING" &&
        (props.session?.billingClass === "PREMIUM" || props.permit)
      ) {
        renewableFailure.current = false;
        engine.current?.retryStreaming();
      }
    }, [props.permit?.reservationId, props.snapshot.state]);
    const loadedSession = useRef<string | null>(null);
    const canLoad = Boolean(
      props.session && (
        loadedSession.current === props.session.id ||
        props.session.billingClass === "PREMIUM" && (props.host || props.snapshot.state === "PLAYING") ||
        props.permit
      ),
    );
    useEffect(() => {
      const element = video.current;
      if (!element || !canLoad || !props.session) return;
      let active = true;
      loadingMedia.current = true;
      mediaLoaded.current = false;
      setReady(false);
      readyRef.current = false;
      setMediaError("");
      shaka.polyfill.installAll();
      if (!shaka.Player.isBrowserSupported()) {
        loadingMedia.current = false;
        setMediaError(
          "This browser cannot play the generated HLS stream. Use a current Chromium browser.",
        );
        return;
      }
      loadedSession.current = props.session.id;
      const player = new shaka.Player();
      engine.current = player;
      player.configure({
        streaming: { bufferingGoal: 1, rebufferingGoal: 0.5, bufferBehind: 2 },
        manifest: {
          hls: { liveSegmentsDelay: 2 },
          retryParameters: { maxAttempts: 3, baseDelay: 1000 },
        },
      });
      player.getNetworkingEngine()?.registerRequestFilter((_type, request) => {
        const p = latest.current;
        if (!p.session) throw new Error("Viewing session is unavailable");
        request.uris = request.uris.map((uri) =>
          mediaUrl(uri, {
            partyId: p.snapshot.partyId,
            deviceSessionId: p.lease.deviceSessionId,
            deviceEpoch: p.lease.epoch,
            connectionGeneration: p.lease.connectionGeneration,
            playbackSessionId: p.session!.id,
            reservationId: p.getPermit()?.reservationId,
          }),
        );
        request.allowCrossSiteCredentials = true;
      });
      player.addEventListener("error", (event) => {
        if (active) {
          const detail = (
            event as unknown as {
              detail: { code?: number; severity?: number; data?: unknown[] };
            }
          ).detail;
          if (!latest.current.host && latest.current.live && detail?.code === 1001) {
            liveRecovery.current = true;
            mediaLoaded.current = false;
            readyRef.current = false;
            setReady(false);
            setMediaError("");
            setReason("Catching up to the host…");
            requestGuestCatchup();
            return;
          }
          if (detail && renewableMediaError(detail)) {
            renewableFailure.current = true;
            if (
              !(
                latest.current.host &&
                latest.current.snapshot.state === "PAUSED" &&
                element.readyState >= 2
              )
            ) {
              readyRef.current = false;
              setReady(false);
              updateReport("BUFFERING");
            }
            return;
          }
          setMediaError(
            `Media unavailable (${(event as unknown as { detail: { code: number } }).detail?.code || "playback error"}). Chat is still available.`,
          );
          readyRef.current = false;
          setReady(false);
          updateReport("ERROR");
        }
      });
      player.addEventListener("buffering", (event) => {
        if (!active) return;
        const buffering = (event as unknown as { buffering: boolean })
          .buffering;
        readyRef.current = !buffering && element.readyState >= 2;
        setReady(readyRef.current);
        updateReport(buffering ? "BUFFERING" : "READY");
      });
      const loadFailed = () => {
        if (!active) return;
        loadingMedia.current = false;
        if (latest.current.live && !latest.current.host) {
          liveRecovery.current = true;
          readyRef.current = false;
          setReady(false);
          setMediaError("");
          setReason("Catching up to the host…");
          requestGuestCatchup();
          return;
        }
        setMediaError("The media source could not be loaded. Check generated media and backend health.");
        updateReport("ERROR");
      };
      const load = async () => {
        if (!active) return;
        loadingMedia.current = true;
        mediaLoaded.current = false;
        readyRef.current = false;
        setReady(false);
        const p = latest.current;
        const anchor = p.snapshot.anchorProgramTime;
        const advancing = p.snapshot.state === "PLAYING"
          ? Math.max(0, p.clock.now() - Date.parse(p.snapshot.anchoredAt)) : 0;
        const start = !p.host && p.live && anchor
          ? new Date(Date.parse(anchor) + advancing) : undefined;
        try {
          await player.load(`/media/${p.snapshot.contentId}/index.m3u8`, start);
          if (!active) return;
          loadingMedia.current = false;
          mediaLoaded.current = true;
          readyRef.current = element.readyState >= 2;
          setReady(readyRef.current);
          updateReport("READY");
        } catch {
          loadFailed();
        }
      };
      reloadLive.current = load;
      void player.attach(element).then(load).catch(loadFailed);
      return () => {
        active = false;
        loadingMedia.current = false;
        mediaLoaded.current = false;
        readyRef.current = false;
        element.pause();
        void player.destroy();
        if (engine.current === player) {
          engine.current = null;
          reloadLive.current = null;
        }
      };
    }, [props.session?.id, props.snapshot.contentRevision, canLoad, retry]);
    useEffect(() => {
      const element = video.current;
      if (!element) return;
      let previousMono = performance.now();
      let previousMedia = element.currentTime;
      let previousAllowed = false;
      let batch: {
        start: number;
        end: number;
        reservationId?: string;
        emit: Props["onInterval"];
      } | null = null;
      const flush = () => {
        if (batch && batch.end > batch.start)
          batch.emit(batch.start, batch.end, batch.reservationId);
        batch = null;
      };
      const sample = () => {
        const p = latest.current;
        const actualProgram=engine.current?.getPlayheadTimeAsDate();
        if(actualProgram)element.dataset.playheadProgramTime=actualProgram.toISOString();
        else delete element.dataset.playheadProgramTime;
        const mono = performance.now();
        const now = p.clock.now(mono);
        const elapsed = mono - previousMono;
        const activePermit = p.getPermit(now);
        let why = gateReason({
          snapshot: p.snapshot,
          nowMs: now,
          session: !!p.session,
          device: !p.terminal,
          ready: readyRef.current,
          premium: p.session?.billingClass === "PREMIUM",
          permit: activePermit,
          deviceUntil: p.lease.validUntil,
          terminal: p.terminal,
        });
        if (liveRecovery.current && !p.host && !mediaLoaded.current) {
          element.pause();
          flush();
          previousMono = mono;
          previousMedia = element.currentTime;
          previousAllowed = false;
          setReason("Catching up to the host…");
          requestGuestCatchup();
          return;
        }
        const earned = measuredElapsed({
          elapsedMs: elapsed,
          mediaDeltaMs: (element.currentTime - previousMedia) * 1000,
          playing: previousAllowed && !element.paused,
          seeking: element.seeking,
          ready: readyRef.current,
        });
        const reservationId = activePermit?.reservationId;
        if (earned && !why) {
          const start = now - earned;
          const boundedStart = Math.max(
            start,
            activePermit ? notBeforeMs(activePermit.notBefore) : -Infinity,
          );
          const end = Math.min(
            now,
            Date.parse(p.snapshot.authorityValidUntil),
            Date.parse(p.snapshot.partyExpiresAt),
            activePermit ? Date.parse(activePermit.validUntil) : Infinity,
          );
          if (batch?.reservationId !== reservationId) flush();
          if (end > boundedStart) {
            if (!batch)
              batch = {
                start: boundedStart,
                end,
                reservationId,
                emit: p.onInterval,
              };
            else batch.end = end;
          }
        } else flush();
        if (batch && batch.end - batch.start >= 1000) flush();
        previousMono = mono;
        previousMedia = element.currentTime;
        previousAllowed = !why;
        let target = targetPosition(p.snapshot, now) / 1000;
        const player = engine.current;
        if (player?.isLive() && p.snapshot.anchorProgramTime) {
          const start = player.getPresentationStartTimeAsDate()?.getTime();
          const range = player.seekRange();
          const advancing =
            p.snapshot.state === "PLAYING"
              ? Math.max(0, now - Date.parse(p.snapshot.anchoredAt))
              : 0;
          const program = new Date(
            Date.parse(p.snapshot.anchorProgramTime) + advancing,
          ).toISOString();
          const position =
            start === undefined
              ? null
              : livePosition(program, start, range.start, range.end);
          if (position === null) {
            element.pause();
            flush();
            previousAllowed = false;
            if (!p.host) {
              setReason("Catching up to the host…");
              if (mediaLoaded.current) requestGuestCatchup();
            } else {
              setReason("Live position left the DVR window · resync your live position");
            }
            return;
          }
          liveRecovery.current = false;
          liveCatchup.current.reset();
          target = position;
        }
        if (Number.isFinite(element.duration))
          target = Math.min(target, element.duration);
        const drift = element.currentTime - target;
        if (why) {
          element.pause();
          const canPreview =
            mediaLoaded.current &&
            (!player?.isLive() || !!p.snapshot.anchorProgramTime) &&
            p.host &&
            p.session &&
            !p.terminal &&
            p.snapshot.state === "PAUSED" &&
            now < Date.parse(p.snapshot.authorityValidUntil) &&
            now < Date.parse(p.snapshot.partyExpiresAt) &&
            now < Date.parse(p.lease.validUntil);
          if (
            canPreview &&
            element.readyState >= 1 &&
            Math.abs(drift) > 0.25 &&
            !element.seeking
          ) {
            flush();
            element.currentTime = target;
            element.playbackRate = 1;
          }
          setReason(why);
          return;
        }
        if (Math.abs(drift) > 2 && !element.seeking) {
          flush();
          element.currentTime = target;
          element.playbackRate = 1;
        } else
          element.playbackRate =
            Math.abs(drift) <= 0.25 ? 1 : drift > 0 ? 0.95 : 1.05;
        setReason("");
        if (element.paused && !blocked)
          void element.play().catch(() => {
            setBlocked(true);
            setReason("Your browser needs a click to start playback");
          });
      };
      const timer = setInterval(sample, 100);
      document.addEventListener("visibilitychange", sample);
      return () => {
        clearInterval(timer);
        document.removeEventListener("visibilitychange", sample);
        flush();
      };
    }, [blocked, props.session?.id]);
    return (
      <div className="player-shell">
        <video
          ref={video}
          playsInline
          muted={muted}
          preload="metadata"
          aria-label="Shared party video"
          onCanPlay={() => {
            readyRef.current = true;
            setReady(true);
            updateReport("READY");
          }}
          onWaiting={() => {
            readyRef.current = false;
            setReady(false);
            updateReport("BUFFERING");
          }}
          onSeeking={() => {
            readyRef.current = false;
            setReady(false);
            updateReport("BUFFERING");
          }}
          onSeeked={() => {
            readyRef.current = true;
            setReady(true);
            updateReport("READY");
          }}
          onEnded={() => {
            updateReport("READY", "PAUSED");
            props.onEnded();
          }}
        />
        <div className="player-vignette" />
        {(reason || mediaError || blocked) && (
          <div className="player-overlay">
            <div className="screen-play small">
              <Play size={25} />
            </div>
            <strong>
              {mediaError
                ? "A moment, please"
                : props.snapshot.state === "PAUSED"
                  ? "The room is taking a pause"
                  : "Staying in sync"}
            </strong>
            <p data-testid="playback-gate">{mediaError || reason}</p>
            {blocked && (
              <Button
                onClick={() => {
                  setBlocked(false);
                  void video.current?.play().catch(() => setBlocked(true));
                }}
              >
                Start playback <Play size={16} />
              </Button>
            )}
            {mediaError && (
              <Button
                variant="secondary"
                onClick={() => setRetry((x) => x + 1)}
              >
                Retry media
              </Button>
            )}
          </div>
        )}
        <div className="player-bottom">
          <span className="player-status">
            <span className={ready ? "dot" : "dot dim"} />
            {props.snapshot.state === "PLAYING" && !reason
              ? "IN SYNC"
              : "WAITING FOR HOST"}
          </span>
          <div>
            <Button
              variant="ghost"
              aria-label={muted ? "Unmute" : "Mute"}
              onClick={() => setMuted((x) => !x)}
            >
              {muted ? <VolumeX size={19} /> : <Volume2 size={19} />}
            </Button>
            <Button
              variant="ghost"
              aria-label="Fullscreen"
              onClick={() =>
                void video.current?.parentElement?.requestFullscreen()
              }
            >
              <Maximize size={18} />
            </Button>
          </div>
        </div>
      </div>
    );
  },
);

