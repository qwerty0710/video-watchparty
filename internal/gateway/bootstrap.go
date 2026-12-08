package gateway

import "strings"

// bootstrapMedia is a loading-only hint. Core still checks Premium host, device,
// immutable session, room lifetime and lease; no viewing interval is authorized.
func bootstrapMedia(content, file, manifest string) bool {
	if file == "index.m3u8" {
		return true
	}
	var segments []string
	for _, line := range strings.Split(manifest, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasSuffix(line, ".ts") && mediaName.MatchString(line) {
			segments = append(segments, line)
		}
	}
	if content != "sample-live-1" {
		return len(segments) > 0 && file == segments[0]
	}
	// Shaka starts near the live edge with a short delay, inside the last 12s.
	start := len(segments) - 6
	if start < 0 {
		start = 0
	}
	for _, segment := range segments[start:] {
		if segment == file {
			return true
		}
	}
	return false
}

// Shaka probes exactly the midpoint segment to discover live codecs/timestamp
// offsets. This hint permits that one unrendered metadata segment, not the DVR.
func metadataProbe(content, file, manifest string) bool {

	var segments []string
	for _, line := range strings.Split(manifest, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasSuffix(line, ".ts") && mediaName.MatchString(line) {
			segments = append(segments, line)
		}
	}
	if content != "sample-live-1" {
		return len(segments) > 0 && file == segments[0]
	}
	return len(segments) > 0 && file == segments[(len(segments)-1)/2]
}
