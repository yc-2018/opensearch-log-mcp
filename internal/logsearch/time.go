package logsearch

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	nowOffsetPattern = regexp.MustCompile(`^now-(\d+)([smhdw])$`)
	tzSuffixPattern  = regexp.MustCompile(`[+-]\d\d:?\d\d$`)
)

const timestampLayout = "2006-01-02T15:04:05Z"

// ParseBound implements the time syntax accepted by the Python MCP server.
// A nil local location uses time.Local. The caller supplies now to make tests
// deterministic and to keep all bounds in one query consistent.
func ParseBound(value string, defaultOffsetHours int, isEnd bool, now time.Time, local *time.Location) (string, error) {
	if local == nil {
		local = time.Local
	}
	now = now.UTC()
	if value == "" {
		bound := now
		if !isEnd {
			bound = bound.Add(-time.Duration(defaultOffsetHours) * time.Hour)
		}
		return bound.Format(timestampLayout), nil
	}

	raw := strings.TrimSpace(value)
	lower := strings.ToLower(raw)
	if lower == "now" {
		return now.Format(timestampLayout), nil
	}
	if lower == "today" || lower == "yesterday" {
		localNow := now.In(local)
		day := localNow
		if lower == "yesterday" {
			day = day.AddDate(0, 0, -1)
		}
		start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, local)
		if isEnd {
			start = start.AddDate(0, 0, 1)
		}
		return start.UTC().Format(timestampLayout), nil
	}
	if match := nowOffsetPattern.FindStringSubmatch(lower); match != nil {
		n, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil {
			return "", fmt.Errorf("invalid time offset %q", raw)
		}
		unit := int64(time.Second)
		switch match[2] {
		case "m":
			unit *= 60
		case "h":
			unit *= 60 * 60
		case "d":
			unit *= 60 * 60 * 24
		case "w":
			unit *= 60 * 60 * 24 * 7
		}
		if n > int64((1<<63-1)/unit) {
			return "", fmt.Errorf("time offset %q is too large", raw)
		}
		return now.Add(-time.Duration(n * unit)).Format(timestampLayout), nil
	}
	if strings.HasSuffix(raw, "Z") || tzSuffixPattern.MatchString(raw) {
		return raw, nil
	}
	if strings.Contains(raw, "T") {
		return raw + "Z", nil
	}
	if parsed, err := time.ParseInLocation("2006-01-02 15:04:05", raw, local); err == nil {
		return parsed.UTC().Format(timestampLayout), nil
	}
	if parsed, err := time.ParseInLocation("2006-01-02", raw, local); err == nil {
		if isEnd {
			parsed = parsed.AddDate(0, 0, 1)
		}
		return parsed.UTC().Format(timestampLayout), nil
	}
	return raw, nil
}

func TimeFilter(from, to string, defaultOffsetHours int, now time.Time, local *time.Location) (map[string]any, error) {
	fromBound, err := ParseBound(from, defaultOffsetHours, false, now, local)
	if err != nil {
		return nil, err
	}
	toBound, err := ParseBound(to, defaultOffsetHours, true, now, local)
	if err != nil {
		return nil, err
	}
	return map[string]any{"range": map[string]any{"@timestamp": map[string]any{"gte": fromBound, "lte": toBound}}}, nil
}
