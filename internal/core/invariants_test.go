package core

import (
	"testing"
	"time"
)

func TestCanonicalEmailDoesNotRewriteAliases(t *testing.T) {
	got, err := canonicalEmail("  Guest.A+party@Example.TEST ")
	if err != nil || got != "guest.a+party@example.test" {
		t.Fatalf("canonical email = %q, %v", got, err)
	}
	for _, s := range []string{"", "a", "a@", "a b@example.test", "Name <a@example.test>"} {
		if _, e := canonicalEmail(s); e == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
func TestRollingOverlapRestoresContinuously(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	start := now.Add(-30*24*time.Hour - time.Minute)
	end := start.Add(2 * time.Minute)
	for i, want := range []int64{60000, 30000, 0} {
		at := now.Add(time.Duration(i) * 30 * time.Second)
		if got := overlapMs(start, end, at.Add(-30*24*time.Hour), at); got != want {
			t.Fatalf("step %d = %d want %d", i, got, want)
		}
	}
}
func TestReadinessCannotResumeOrRestorePreSeekAnchor(t *testing.T) {
	p := playback{Sequence: 5, State: "PLAYING", Position: 5000, Readiness: "READY", MediaSequence: 4}
	r := mediaReport{MediaSequence: 5, ObservedSequence: 4, Readiness: "BUFFERING", RequestedState: "PLAYING", PositionMs: 1}
	changed, err := applyReport(&p, r, "digest", time.Now())
	if err != nil || !changed || p.State != "PAUSED" || p.Position != 5000 {
		t.Fatalf("stale safety pause: %+v %v", p, err)
	}
	r.MediaSequence = 6
	r.ObservedSequence = p.Sequence
	r.Readiness = "READY"
	_, err = applyReport(&p, r, "ready", time.Now())
	if err != nil || p.State != "PAUSED" {
		t.Fatal("READY resumed playback", err)
	}
	r.PositionMs = 99
	if _, err = applyReport(&p, r, "conflict", time.Now()); err == nil {
		t.Fatal("accepted same sequence different payload")
	}
}

func TestLivePresentationPositionIsNotDVRDuration(t *testing.T) {
	id := "sample-live-1"
	now := time.Now()
	p := playback{Content: &id, State: "PLAYING", Position: 240000, Anchor: now.Add(-time.Second), Until: now.Add(time.Second)}
	if got := positionAt(p, now); got != 241000 {
		t.Fatalf("live position incorrectly clamped %d", got)
	}
	if !validPosition(id, 241000) || contentDuration(id) < 241000 {
		t.Fatal("live presentation position treated as finite VOD")
	}
}
func FuzzRollingOverlap(f *testing.F) {
	f.Add(int64(0), int64(120000), int64(60000), int64(60000))
	f.Add(int64(-2592000000), int64(120000), int64(-2591940000), int64(60000))
	f.Fuzz(func(t *testing.T, start, duration, window, width int64) {
		start = int64(uint64(start)%10000000000) - 5000000000
		window = int64(uint64(window)%10000000000) - 5000000000
		duration = int64(uint64(duration)%2592000001) + 1
		width = int64(uint64(width)%2592000001) + 1
		base := time.Unix(0, 0).UTC()
		a := base.Add(time.Duration(start) * time.Millisecond)
		b := a.Add(time.Duration(duration) * time.Millisecond)
		c := base.Add(time.Duration(window) * time.Millisecond)
		d := c.Add(time.Duration(width) * time.Millisecond)
		got := overlapMs(a, b, c, d)
		if got < 0 || got > duration || got > width || got != overlapMs(c, d, a, b) {
			t.Fatalf("invalid overlap %d", got)
		}
		if translated := overlapMs(a.Add(time.Hour), b.Add(time.Hour), c.Add(time.Hour), d.Add(time.Hour)); translated != got {
			t.Fatal("translation changed overlap")
		}
	})
}
func FuzzApplyReportNeverResumesPaused(f *testing.F) {
	f.Add(uint8(0), uint8(0), uint8(1))
	f.Add(uint8(3), uint8(2), uint8(0))
	f.Fuzz(func(t *testing.T, readiness, requested, step uint8) {
		p := playback{Sequence: 7, State: "PAUSED", MediaSequence: 5, Digest: "repeat", Position: 5000}
		ready := []string{"READY", "BUFFERING", "LOADING", "ERROR"}[readiness%4]
		intent := []string{"PAUSED", "PLAYING"}[requested%2]
		r := mediaReport{MediaSequence: 5 + int64(step%4), ObservedSequence: 7, Readiness: ready, RequestedState: intent, PositionMs: 5000}
		_, e := applyReport(&p, r, "repeat", time.Unix(1, 0))
		if e != nil {
			t.Fatal(e)
		}
		if p.State != "PAUSED" || p.Sequence != 7 || p.MediaSequence < 5 {
			t.Fatalf("report resumed or regressed canonical state %+v", p)
		}
		old := p
		if _, e = applyReport(&p, mediaReport{MediaSequence: 4}, "old", time.Unix(2, 0)); e == nil || p != old {
			t.Fatal("old report mutated state")
		}
	})
}
