import { clipViewingRange, notBeforeMs } from "./domain";
import { useEffect, useRef, useState } from "react";
import { api, ApiError, errorText } from "./api";
import type { Lease, MonoClock, Permit, Session, Snapshot } from "./domain";
export function useViewingSession(
  partyId: string,
  lease: Lease | null,
  snapshot: Snapshot | null,
  premium: boolean,
  clock: MonoClock,
  terminal: boolean,
) {
  const [session, setSession] = useState<Session | null>(null);
  const [permits, setPermits] = useState<Permit[]>([]);
  const permitsRef = useRef<Permit[]>([]);
  const [error, setError] = useState("");
  const [tick, setTick] = useState(0);
  const ordinals = useRef(new Map<string, number>());
  const reportedEnds=useRef(new Map<string,number>());
  const reservationPending = useRef(false);
  const retryAt = useRef(0);
  const stablePermitRequest = useRef(crypto.randomUUID());
  const identity = [
    partyId,
    lease?.epoch,
    lease?.connectionGeneration,
    snapshot?.contentRevision,
    snapshot?.hostEpoch,
    premium,
  ].join(":");
  const currentIdentity = useRef(identity);
  currentIdentity.current = identity;
  useEffect(() => {
    setSession(null);
    setPermits([]);
    permitsRef.current = [];
    setError("");
    retryAt.current = 0;
    stablePermitRequest.current = crypto.randomUUID();
    if (!lease || !snapshot?.contentId || terminal) return;
    let active = true;
    api<Session>("/playback-sessions", {
      partyId,
      deviceSessionId: lease.deviceSessionId,
      deviceEpoch: lease.epoch,
      connectionGeneration: lease.connectionGeneration,
      contentRevision: snapshot.contentRevision,
    })
      .then((r) => {
        if (active) {
          if (!ordinals.current.has(r.id))
            ordinals.current.set(r.id, r.nextOrdinal || 0);
          setSession(r);
        }
      })
      .catch((e) => {
        if (active) setError(errorText(e));
      });
    return () => {
      active = false;
    };
  }, [identity, terminal]);
  useEffect(() => {
    const t = setInterval(() => setTick((x) => x + 1), 200);
    return () => clearInterval(t);
  }, []);
  const now = clock.now();
  const permit =
    permits.find(
      (p) =>
        p.playbackSessionId === session?.id &&
        notBeforeMs(p.notBefore) <= now &&
        Date.parse(p.validUntil) > now,
    ) || null;
  useEffect(() => {
    if (
      !session ||
      !lease ||
      !snapshot ||
      premium ||
      terminal ||
      snapshot.state !== "PLAYING" ||
      now >= Date.parse(snapshot.authorityValidUntil) ||
      reservationPending.current ||
      performance.now() < retryAt.current
    )
      return;
    const valid = permits.filter((p) => Date.parse(p.validUntil) > now);
    const last = valid.at(-1);
    if (valid.length >= 2 || (last && Date.parse(last.validUntil) - now > 1000))
      return;
    const requestedIdentity = identity;
    reservationPending.current = true;
    api<Permit>(`/parties/${partyId}/permits`, {
      requestId: stablePermitRequest.current,
      playbackSessionId: session.id,
      deviceSessionId: lease.deviceSessionId,
      deviceEpoch: lease.epoch,
      connectionGeneration: lease.connectionGeneration,
      contentRevision: snapshot.contentRevision,
      requestedMs: 5000,
    })
      .then((p) => {
        if (
          currentIdentity.current === requestedIdentity &&
          p.playbackSessionId === session.id
        ) {
          setPermits(
            (old) =>
              (permitsRef.current = [
                ...old.filter(
                  (x) =>
                    Date.parse(x.validUntil) > clock.now() &&
                    x.reservationId !== p.reservationId,
                ),
                p,
              ]),
          );
          stablePermitRequest.current = crypto.randomUUID();
          setError("");
        }
      })
      .catch((e) => {
        setError(errorText(e));
        const wait =
          e instanceof ApiError && e.code === "ALLOWANCE_EXHAUSTED"
            ? 30000
            : e instanceof ApiError &&
                typeof e.details.retryAfterMs === "number"
              ? Math.max(1000, e.details.retryAfterMs)
              : 3000;
        retryAt.current = performance.now() + wait;
      })
      .finally(() => {
        reservationPending.current = false;
      });
  }, [tick, session, lease, snapshot, premium, terminal]);
  const reportInterval = (
    start: number,
    end: number,
    reservationId?: string,
  ) => {
    if (!session || !lease || end <= start) return;
    const range=clipViewingRange(start,end,reportedEnds.current.get(session.id) ?? -Infinity);
    if(!range)return;start=range.start;end=range.end;reportedEnds.current.set(session.id,end);
    const body = {
      requestId: crypto.randomUUID(),
      ordinal: ordinals.current.get(session.id) || 0,
      authorityVersion: snapshot?.authorityVersion,
      deviceEpoch: lease.epoch,
      connectionGeneration: lease.connectionGeneration,
      intervals: [
        {
          startAt: new Date(start).toISOString(),
          endAt: new Date(end).toISOString(),
          ...(reservationId ? { reservationId } : {}),
        },
      ],
      final: false,
    };
    ordinals.current.set(session.id, body.ordinal + 1);
    const path = `/playback-sessions/${session.id}/intervals`;
    const submit = (attempt: number) =>
      api(path, body, { key: body.requestId }).catch((e) => {
        if (attempt < 2)
          setTimeout(() => void submit(attempt + 1), 1000 * (attempt + 1));
        else setError(errorText(e));
      });
    // Keep the original measured timestamps; allow clock uncertainty to pass before receipt validation.
    setTimeout(() => void submit(0), Math.ceil(clock.uncertaintyMs() + 25));
  };
  const getPermit = (when = clock.now()) =>
    permitsRef.current.find(
      (p) =>
        p.playbackSessionId === session?.id &&
        notBeforeMs(p.notBefore) <= when &&
        Date.parse(p.validUntil) > when,
    ) || null;
  return { session, permit, getPermit, error, reportInterval };
}

