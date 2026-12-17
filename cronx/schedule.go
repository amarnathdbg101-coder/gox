package cronx

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule kisi job ke next execution time ko calculate karta hai.
type Schedule interface {
	Next(after time.Time) time.Time
}

// intervalSchedule fixed duration (@every 5s) ke liye schedule hai.
type intervalSchedule struct {
	every time.Duration
}

func (s intervalSchedule) Next(after time.Time) time.Time {
	return after.Add(s.every)
}

// cronSchedule standard 5-field cron expression ko uint64 bitmasks me store karta hai.
// DSA/DAA: Bitmask representation se har field match O(1) bitwise AND me hota hai (zero allocations!).
type cronSchedule struct {
	minutes uint64 // bits 0..59
	hours   uint64 // bits 0..23
	dom     uint64 // bits 1..31
	months  uint64 // bits 1..12
	dow     uint64 // bits 0..6 (0 = Sunday)
}

// ParseSchedule "@every 10s", "@hourly", "@daily", ya standard 5-field cron ("*/5 * * * *") parse karta hai.
func ParseSchedule(spec string) (Schedule, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("cronx: schedule spec cannot be empty")
	}

	if strings.HasPrefix(spec, "@every ") {
		rawDur := strings.TrimSpace(strings.TrimPrefix(spec, "@every "))
		d, err := time.ParseDuration(rawDur)
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("cronx: invalid @every duration %q", rawDur)
		}
		return intervalSchedule{every: d}, nil
	}

	switch strings.ToLower(spec) {
	case "@yearly", "@annually":
		spec = "0 0 1 1 *"
	case "@monthly":
		spec = "0 0 1 * *"
	case "@weekly":
		spec = "0 0 * * 0"
	case "@daily", "@midnight":
		spec = "0 0 * * *"
	case "@hourly":
		spec = "0 * * * *"
	}

	fields := strings.Fields(spec)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cronx: expected 5 cron fields (min hour dom month dow), got %d in %q", len(fields), spec)
	}

	mins, err := parseField(fields[0], 0, 59, false)
	if err != nil {
		return nil, fmt.Errorf("cronx: minute field: %w", err)
	}
	hrs, err := parseField(fields[1], 0, 23, false)
	if err != nil {
		return nil, fmt.Errorf("cronx: hour field: %w", err)
	}
	dom, err := parseField(fields[2], 1, 31, false)
	if err != nil {
		return nil, fmt.Errorf("cronx: day-of-month field: %w", err)
	}
	months, err := parseField(fields[3], 1, 12, false)
	if err != nil {
		return nil, fmt.Errorf("cronx: month field: %w", err)
	}
	dow, err := parseField(fields[4], 0, 6, true)
	if err != nil {
		return nil, fmt.Errorf("cronx: day-of-week field: %w", err)
	}

	return &cronSchedule{
		minutes: mins,
		hours:   hrs,
		dom:     dom,
		months:  months,
		dow:     dow,
	}, nil
}

func (c *cronSchedule) Next(after time.Time) time.Time {
	// Next whole minute se search start karein (timezone-safe, Truncate quirks se free)
	t := time.Date(after.Year(), after.Month(), after.Day(), after.Hour(), after.Minute()+1, 0, 0, after.Location())
	limit := after.Add(5 * 365 * 24 * time.Hour)

	for t.Before(limit) {
		if (c.months & (1 << uint(t.Month()))) == 0 {
			// Agle month ki 1st date par jump karein
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}
		if (c.dom&(1<<uint(t.Day()))) == 0 || (c.dow&(1<<uint(t.Weekday()))) == 0 {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}
		if (c.hours & (1 << uint(t.Hour()))) == 0 {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, t.Location())
			continue
		}
		if (c.minutes & (1 << uint(t.Minute()))) == 0 {
			t = t.Add(time.Minute)
			continue
		}
		return t
	}
	return time.Time{}
}

func parseField(expr string, min, max int, isDOW bool) (uint64, error) {
	var bits uint64
	for _, part := range strings.Split(expr, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return 0, fmt.Errorf("empty token in %q", expr)
		}

		rangePart, stepStr, hasStep := strings.Cut(part, "/")
		step := 1
		if hasStep {
			var err error
			step, err = strconv.Atoi(stepStr)
			if err != nil || step <= 0 {
				return 0, fmt.Errorf("invalid step %q", stepStr)
			}
		}

		var start, end int
		if rangePart == "*" {
			start, end = min, max
		} else if loStr, hiStr, isRange := strings.Cut(rangePart, "-"); isRange {
			var err error
			start, err = strconv.Atoi(loStr)
			if err != nil {
				return 0, fmt.Errorf("invalid range start %q", loStr)
			}
			end, err = strconv.Atoi(hiStr)
			if err != nil {
				return 0, fmt.Errorf("invalid range end %q", hiStr)
			}
			if isDOW && end == 7 {
				end = 6
				bits |= 1 << 0 // 7 means Sunday (0)
			}
		} else {
			val, err := strconv.Atoi(rangePart)
			if err != nil {
				return 0, fmt.Errorf("invalid value %q", rangePart)
			}
			if isDOW && val == 7 {
				val = 0
			}
			start, end = val, val
		}

		if start < min || end > max || start > end {
			return 0, fmt.Errorf("value out of bounds [%d..%d] in %q", min, max, part)
		}

		for v := start; v <= end; v += step {
			bits |= 1 << uint(v)
		}
	}
	return bits, nil
}
