package gateway

import (
	"strconv"
	"strings"
	"time"
)

type segmentHint struct {
	listed                   bool
	startMs, endMs           int64
	programStart, programEnd time.Time
}

func manifestHint(raw, file string) segmentHint {
	var position int64
	var duration int64
	var program time.Time
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#EXT-X-PROGRAM-DATE-TIME:") {
			value := strings.TrimPrefix(line, "#EXT-X-PROGRAM-DATE-TIME:")
			program, _ = time.Parse(time.RFC3339Nano, value)
			if program.IsZero() {
				program, _ = time.Parse("2006-01-02T15:04:05.999999999-0700", value)
			}
			continue
		}
		if strings.HasPrefix(line, "#EXTINF:") {
			seconds, e := strconv.ParseFloat(strings.TrimSuffix(strings.SplitN(strings.TrimPrefix(line, "#EXTINF:"), ",", 2)[0], ","), 64)
			if e != nil || seconds <= 0 || seconds > 10 {
				return segmentHint{}
			}
			duration = int64(seconds * 1000)
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if duration == 0 || !mediaName.MatchString(line) {
			return segmentHint{}
		}
		end := position + duration
		programEnd := program
		if !program.IsZero() {
			programEnd = program.Add(time.Duration(duration) * time.Millisecond)
		}
		if line == file {
			return segmentHint{true, position, end, program, programEnd}
		}
		position = end
		program = programEnd
		duration = 0
	}
	return segmentHint{}
}
