export type Snapshot = {
  partyId: string;
  contentId: string | null;
  contentRevision: number;
  hostEpoch: number;
  authorityVersion: number;
  sequence: number;
  state: "PAUSED" | "PLAYING";
  lastHostMediaSequence: number;
  hostReadiness: string;
  anchorPositionMs: number;
  anchorProgramTime: string | null;
  anchoredAt: string;
  rate: number;
  reason: string | null;
  authorityValidUntil: string;
  partyExpiresAt: string;
  serverTime: string;
};
export type Lease = {
  partyId: string;
  accountId: string;
  deviceSessionId: string;
  epoch: number;
  connectionGeneration: number;
  validUntil: string;
};
export type Permit = {
  reservationId: string;
  playbackSessionId: string;
  notBefore: string;
  validUntil: string;
  reservedMs: number;
  token: string;
};
export type Session = {
  id: string;
  contentId: string;
  contentRevision: number;
  billingClass: "PREMIUM" | "SPONSORED";
  nextOrdinal?: number;
  endedAt: string | null;
};
export type HostReport = {
  mediaSequence: number;
  observedSequence: number;
  contentId: string | null;
  contentRevision: number;
  readiness: "READY" | "BUFFERING" | "LOADING" | "ERROR";
  requestedState: "PAUSED" | "PLAYING";
  positionMs: number;
  programTime: string | null;
};
export type Account = {
  id: string;
  email: string;
  displayName: string;
  premium: boolean;
};
export type CatalogItem = {
  id: string;
  title: string;
  kind: string;
  durationMs: number;
  url: string;
};
export type Admission = {
  role: string;
  deviceLease: Lease;
  snapshot: Snapshot;
  participants: Array<{ accountId: string; displayName: string; role: string }>;
  quota?: Quota;
  serverTime: string;
  socketUrl: string;
};
export type Quota = {
  limitMs: number;
  consumedMs: number;
  reservedMs: number;
  availableMs: number;
  confirmedMs: number;
  uncertainMs: number;
};
export function acceptSnapshot(
  current: Snapshot | null,
  next: Snapshot,
): boolean {
  return (
    !current ||
    next.hostEpoch > current.hostEpoch ||
    (next.hostEpoch === current.hostEpoch &&
      next.authorityVersion > current.authorityVersion &&
      next.sequence >= current.sequence)
  );
}
export class MonoClock {
  private offset: number | null = null;
  private samples: Array<{ offset: number; rtt: number }> = [];
  sample(serverTime: string, receivedMono: number, sentMono?: number) {
    if (sentMono === undefined) {
      if (Number.isFinite(Date.parse(serverTime)))
        this.offset = Date.parse(serverTime) - receivedMono;
      this.samples = [];
      return;
    }
    const rtt = receivedMono - sentMono;
    if (rtt < 0 || rtt > 2000 || !Number.isFinite(Date.parse(serverTime)))
      return;
    this.samples.push({
      offset: Date.parse(serverTime) - (receivedMono + sentMono) / 2,
      rtt,
    });
    this.samples = this.samples.slice(-8);
    this.offset = [...this.samples].sort((a, b) => a.rtt - b.rtt)[0].offset;
  }
  uncertaintyMs() {
    return this.samples.length
      ? Math.min(...this.samples.map((s) => s.rtt)) / 2
      : 250;
  }
  now(mono = performance.now()) {
    return this.offset === null ? NaN : mono + this.offset;
  }
  deadline(value: string) {
    return this.offset === null ? -Infinity : Date.parse(value) - this.offset;
  }
}
export function gateReason(p: {
  snapshot: Snapshot | null;
  nowMs: number;
  session: boolean;
  device: boolean;
  ready: boolean;
  premium: boolean;
  permit?: Permit | null;
  deviceUntil?: string;
  terminal?: boolean;
}): string | null {
  const s = p.snapshot;
  if (!p.device) return "This device is no longer active";
  if (p.terminal || !s || !Number.isFinite(p.nowMs))
    return "Waiting for authoritative state";
  if (p.nowMs >= Date.parse(s.partyExpiresAt)) return "This party has expired";
  if (p.nowMs >= Date.parse(s.authorityValidUntil))
    return "Host authority expired · waiting for host";
  if (p.deviceUntil && p.nowMs >= Date.parse(p.deviceUntil))
    return "Device lease expired";
  if (s.state !== "PLAYING") return s.reason || "Host has paused playback";
  if (!p.session) return "Opening viewing session";
  if (
    !p.premium &&
    (!p.permit ||
      p.nowMs < notBeforeMs(p.permit.notBefore) ||
      p.nowMs >= Date.parse(p.permit.validUntil))
  )
    return "Waiting for sponsored allowance";
  if (!p.ready) return "Preparing your player";
  return null;
}
export type MediaProof = {
  partyId: string;
  deviceSessionId: string;
  deviceEpoch: number;
  connectionGeneration: number;
  playbackSessionId: string;
  reservationId?: string;
};
export function mediaUrl(uri: string, proof: MediaProof) {
  const u = new URL(uri, globalThis.location?.origin || "http://localhost");
  for (const [key, val] of Object.entries(proof)) {
    if (val !== undefined) u.searchParams.set(key, String(val));
    else u.searchParams.delete(key);
  }
  return u.toString();
}
export function measuredElapsed(p: {
  elapsedMs: number;
  mediaDeltaMs: number;
  playing: boolean;
  seeking: boolean;
  ready: boolean;
}) {
  return p.playing &&
    !p.seeking &&
    p.ready &&
    p.mediaDeltaMs > 0 &&
    p.mediaDeltaMs <= p.elapsedMs * 1.5 + 100
    ? Math.max(0, Math.min(p.elapsedMs, 5000))
    : 0;
}
export function livePosition(
  programTime: string,
  presentationStartEpoch: number,
  start: number,
  end: number,
) {
  const position = (Date.parse(programTime) - presentationStartEpoch) / 1000;
  return Number.isFinite(position) && position >= start && position <= end
    ? position
    : null;
}
export function targetPosition(s: Snapshot, now: number) {
  return Math.max(
    0,
    s.anchorPositionMs +
      (s.state === "PLAYING"
        ? Math.max(0, now - Date.parse(s.anchoredAt)) * s.rate
        : 0),
  );
}
export const REACTIONS = ["👍", "❤️", "😂", "😮", "😢", "🔥"] as const;

export function renewableMediaError(error: {
  code?: number;
  severity?: number;
  data?: unknown[];
}) {
  return (
    error.severity === 1 ||
    (error.code === 1001 && [403, 423, 503].includes(Number(error.data?.[1])))
  );
}

export function notBeforeMs(value: string) {
  const fraction = value.match(/\.(\d+)(?:Z|[+-]\d{2}:\d{2})$/)?.[1] || "";
  return Date.parse(value) + (/[^0]/.test(fraction.slice(3)) ? 1 : 0);
}

// Re-estimated server clocks may move by a few milliseconds between samples.
// Preserve real gaps and never submit elapsed time that was already reported.
export function clipViewingRange(start:number,end:number,previousEnd:number) {
 if(!Number.isFinite(start)||!Number.isFinite(end))return null;
 const boundedStart=Math.max(Math.ceil(start),previousEnd);
 const boundedEnd=Math.floor(end);
 return boundedEnd>boundedStart?{start:boundedStart,end:boundedEnd}:null;
}


export function mediaPositionMs(seconds: number, durationMs?: number) {
  const position = Number.isFinite(seconds) ? Math.max(0, Math.round(seconds * 1000)) : 0;
  return durationMs !== undefined && Number.isFinite(durationMs) && durationMs >= 0
    ? Math.min(position, Math.floor(durationMs))
    : position;
}
