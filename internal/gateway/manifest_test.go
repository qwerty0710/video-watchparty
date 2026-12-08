package gateway

import "testing"

func TestManifestHintUsesDurationsAndProgramDates(t *testing.T) {
	raw := "#EXTM3U\n#EXT-X-PROGRAM-DATE-TIME:2026-12-08T12:00:00Z\n#EXTINF:2.000,\nsegment-100.ts\n#EXTINF:2.000,\nsegment-101.ts\n"
	hint := manifestHint(raw, "segment-101.ts")
	if !hint.listed || hint.startMs != 2000 || hint.endMs != 4000 || hint.programStart.Format("15:04:05") != "12:00:02" {
		t.Fatalf("wrong trusted hint: %+v", hint)
	}
	if manifestHint(raw, "segment-999.ts").listed {
		t.Fatal("unlisted segment authorized")
	}
}

func TestManifestHintAcceptsFFmpegISOOffsetWithoutColon(t *testing.T) {
	hint := manifestHint("#EXTM3U\n#EXT-X-PROGRAM-DATE-TIME:2026-12-08T02:19:38.000+0530\n#EXTINF:2,\nsegment-1.ts\n", "segment-1.ts")
	if hint.programStart.IsZero() || hint.programStart.UTC().Format("15:04:05") != "20:49:38" {
		t.Fatalf("FFmpeg program timestamp lost: %+v", hint)
	}
}
