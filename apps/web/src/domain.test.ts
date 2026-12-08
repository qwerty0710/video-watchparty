import { describe, it, expect } from "vitest";
const domain = (await import("./domain").catch(() => ({}))) as Record<
  string,
  any
>;
const snapshot = {
  partyId: "p",
  hostEpoch: 2,
  authorityVersion: 5,
  sequence: 3,
  state: "PLAYING",
  contentId: "sample-vod-1",
  contentRevision: 1,
  anchorPositionMs: 1000,
  anchorProgramTime: null,
  anchoredAt: "2026-12-07T12:00:00Z",
  authorityValidUntil: "2026-12-07T12:00:05Z",
  partyExpiresAt: "2026-12-08T12:00:00Z",
  serverTime: "2026-12-07T12:00:00Z",
  rate: 1,
};
describe("authoritative client rules", () => {
  it("rounds microsecond permit starts upward so reports never predate authorization", () => {
    expect(domain.notBeforeMs).toBeTypeOf("function");
    expect(domain.notBeforeMs("2026-12-07T12:00:00.000001Z")).toBe(
      Date.parse(snapshot.serverTime) + 1,
    );
    expect(domain.notBeforeMs("2026-12-07T12:00:00.123000Z")).toBe(
      Date.parse(snapshot.serverTime) + 123,
    );
    expect(domain.notBeforeMs("2026-12-07T17:30:00.123999+05:30")).toBe(
      Date.parse(snapshot.serverTime) + 124,
    );
  });
  it("bounds clock uncertainty by half the measured round trip", () => {
    const c = new domain.MonoClock();
    c.sample(snapshot.serverTime, 100);
    expect(c.uncertaintyMs()).toBe(250);
    c.sample(snapshot.serverTime, 110, 100);
    expect(c.uncertaintyMs()).toBe(5);
  });
  it("distinguishes permit rollover from fatal codec errors", () => {
    expect(domain.renewableMediaError).toBeTypeOf("function");
    expect(
      domain.renewableMediaError({
        code: 1001,
        data: ["segment.ts", 403],
        severity: 2,
      }),
    ).toBe(true);
    expect(
      domain.renewableMediaError({ code: 3016, data: [], severity: 2 }),
    ).toBe(false);
  });
  it("replaces the bootstrap clock estimate with measured server samples", () => {
    const c = new domain.MonoClock();
    c.sample(snapshot.serverTime, 100);
    c.sample(
      new Date(Date.parse(snapshot.serverTime) + 1500).toISOString(),
      1110,
      1100,
    );
    expect(c.now(1110)).toBe(Date.parse(snapshot.serverTime) + 1505);
  });
  it("accepts freshness at the same timeline sequence", () => {
    expect(domain.acceptSnapshot).toBeTypeOf("function");
    expect(
      domain.acceptSnapshot(snapshot, { ...snapshot, authorityVersion: 6 }),
    ).toBe(true);
  });
  it("rejects reordered authority and regressing canonical state", () => {
    expect(domain.acceptSnapshot).toBeTypeOf("function");
    expect(
      domain.acceptSnapshot(snapshot, { ...snapshot, authorityVersion: 4 }),
    ).toBe(false);
    expect(
      domain.acceptSnapshot(snapshot, {
        ...snapshot,
        authorityVersion: 6,
        sequence: 2,
      }),
    ).toBe(false);
    expect(
      domain.acceptSnapshot(snapshot, {
        ...snapshot,
        hostEpoch: 1,
        authorityVersion: 99,
      }),
    ).toBe(false);
  });
  it("uses monotonic authority cutoffs even after wall-clock changes", () => {
    expect(domain.MonoClock).toBeTypeOf("function");
    const c = new domain.MonoClock();
    c.sample(snapshot.serverTime, 100);
    expect(c.deadline(snapshot.authorityValidUntil)).toBe(5100);
    expect(c.now(2100)).toBe(Date.parse(snapshot.serverTime) + 2000);
  });
  it("fails closed without valid session, device, readiness or sponsored permit", () => {
    expect(domain.gateReason).toBeTypeOf("function");
    const base = {
      snapshot,
      nowMs: Date.parse(snapshot.serverTime),
      session: true,
      device: true,
      ready: true,
      premium: true,
    };
    expect(domain.gateReason(base)).toBe(null);
    expect(
      domain.gateReason({
        ...base,
        nowMs: Date.parse(snapshot.authorityValidUntil),
      }),
    ).toMatch(/authority/i);
    expect(domain.gateReason({ ...base, premium: false })).toMatch(
      /allowance/i,
    );
    expect(domain.gateReason({ ...base, device: false })).toMatch(/device/i);
  });
  it("protects every media request using the current proof", () => {
    expect(domain.mediaUrl).toBeTypeOf("function");
    const u = new URL(
      domain.mediaUrl("/media/sample-vod-1/seg01.ts", {
        partyId: "p",
        deviceSessionId: "d",
        deviceEpoch: 2,
        connectionGeneration: 3,
        playbackSessionId: "s",
        reservationId: "r",
      }),
      "http://localhost",
    );
    expect(u.searchParams.get("playbackSessionId")).toBe("s");
    expect(u.searchParams.get("deviceEpoch")).toBe("2");
    expect(u.searchParams.get("reservationId")).toBe("r");
  });
  it("never measures seek distance, paused or buffering media", () => {
    expect(domain.measuredElapsed).toBeTypeOf("function");
    expect(
      domain.measuredElapsed({
        elapsedMs: 1000,
        mediaDeltaMs: 60000,
        playing: true,
        seeking: true,
        ready: true,
      }),
    ).toBe(0);
    expect(
      domain.measuredElapsed({
        elapsedMs: 1000,
        mediaDeltaMs: 1000,
        playing: true,
        seeking: false,
        ready: false,
      }),
    ).toBe(0);
    expect(
      domain.measuredElapsed({
        elapsedMs: 1000,
        mediaDeltaMs: 1000,
        playing: true,
        seeking: false,
        ready: true,
      }),
    ).toBe(1000);
  });
  it("maps live program timestamps to the same DVR presentation position", () => {
    expect(domain.livePosition).toBeTypeOf("function");
    expect(
      domain.livePosition(
        "2026-12-07T12:00:20Z",
        Date.parse("2026-12-07T12:00:00Z"),
        0,
        120,
      ),
    ).toBe(20);
    expect(
      domain.livePosition(
        "2026-12-07T11:59:59Z",
        Date.parse("2026-12-07T12:00:00Z"),
        0,
        120,
      ),
    ).toBe(null);
  });
});

it("clock corrections cannot overlap a previously reported viewing range", () => {
 expect(domain.clipViewingRange(1998.7,3000.9,2000)).toEqual({start:2000,end:3000});
 expect(domain.clipViewingRange(1998,2000,2000)).toBeNull();
 expect(domain.clipViewingRange(4000.2,5000,3000)).toEqual({start:4001,end:5000});
});
