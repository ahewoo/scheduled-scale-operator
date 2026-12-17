// Package scheduler evaluates five-field cron expressions without external
// dependencies so schedule decisions stay deterministic and easy to test.
package scheduler

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule is the evaluator's view of a ScheduledScale schedule entry.
type Schedule struct {
	Name     string
	Cron     string
	Replicas int32
}

type cronExpr struct {
	minute uint64
	hour   uint64
	dom    uint64
	month  uint64
	dow    uint64

	domWildcard bool
	dowWildcard bool
}

// Compile parses a five-field cron expression: minute hour day-of-month month
// day-of-week. Fields accept *, single values, comma lists, ranges, and steps.
// Day-of-week accepts 0-7 where both 0 and 7 mean Sunday.
func Compile(expr string) (*cronExpr, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("expected 5 fields, got %d in %q", len(fields), expr)
	}

	minute, _, err := parseField(fields[0], 0, 59, false)
	if err != nil {
		return nil, fmt.Errorf("minute: %w", err)
	}
	hour, _, err := parseField(fields[1], 0, 23, false)
	if err != nil {
		return nil, fmt.Errorf("hour: %w", err)
	}
	dom, domWildcard, err := parseField(fields[2], 1, 31, false)
	if err != nil {
		return nil, fmt.Errorf("day-of-month: %w", err)
	}
	month, _, err := parseField(fields[3], 1, 12, false)
	if err != nil {
		return nil, fmt.Errorf("month: %w", err)
	}
	dow, dowWildcard, err := parseField(fields[4], 0, 7, true)
	if err != nil {
		return nil, fmt.Errorf("day-of-week: %w", err)
	}

	return &cronExpr{
		minute:      minute,
		hour:        hour,
		dom:         dom,
		month:       month,
		dow:         dow,
		domWildcard: domWildcard,
		dowWildcard: dowWildcard,
	}, nil
}

func parseField(field string, lo, hi int, sundayAlias bool) (uint64, bool, error) {
	if field == "" {
		return 0, false, fmt.Errorf("empty field")
	}
	wildcard := field == "*" || strings.HasPrefix(field, "*/")
	var bits uint64

	for _, part := range strings.Split(field, ",") {
		if part == "" {
			return 0, false, fmt.Errorf("empty list element in %q", field)
		}

		step := 1
		rangePart := part
		hasStep := false
		if i := strings.IndexByte(part, '/'); i >= 0 {
			hasStep = true
			rangePart = part[:i]
			parsed, err := strconv.Atoi(part[i+1:])
			if err != nil || parsed <= 0 {
				return 0, false, fmt.Errorf("invalid step in %q", part)
			}
			step = parsed
		}

		var start, end int
		switch {
		case rangePart == "*":
			start, end = lo, hi
		case strings.Contains(rangePart, "-"):
			bounds := strings.SplitN(rangePart, "-", 2)
			var err error
			start, err = strconv.Atoi(bounds[0])
			if err != nil {
				return 0, false, fmt.Errorf("invalid range %q", part)
			}
			end, err = strconv.Atoi(bounds[1])
			if err != nil {
				return 0, false, fmt.Errorf("invalid range %q", part)
			}
		default:
			value, err := strconv.Atoi(rangePart)
			if err != nil {
				return 0, false, fmt.Errorf("invalid value %q", part)
			}
			start, end = value, value
			if hasStep {
				end = hi
			}
		}

		if start < lo || end > hi || start > end {
			return 0, false, fmt.Errorf("value out of range in %q", part)
		}
		for value := start; value <= end; value += step {
			bit := value
			if sundayAlias && bit == 7 {
				bit = 0
			}
			bits |= 1 << uint(bit)
		}
	}

	return bits, wildcard, nil
}

// Match reports whether t falls on a minute described by the expression.
// Day-of-month and day-of-week follow standard cron semantics: when both are
// restricted, either matching is sufficient.
func (e *cronExpr) Match(t time.Time) bool {
	if e.minute&(1<<uint(t.Minute())) == 0 ||
		e.hour&(1<<uint(t.Hour())) == 0 ||
		e.month&(1<<uint(t.Month())) == 0 {
		return false
	}

	domMatch := e.dom&(1<<uint(t.Day())) != 0
	dowMatch := e.dow&(1<<uint(t.Weekday())) != 0
	if e.domWildcard || e.dowWildcard {
		return domMatch && dowMatch
	}
	return domMatch || dowMatch
}

// DesiredReplicas evaluates schedules in order and returns the replica count of
// the first matching entry, clamped to [minReplicas, maxReplicas]. matched is
// false when no schedule matches now, telling the caller to keep the current
// replica count unchanged.
func DesiredReplicas(schedules []Schedule, now time.Time, minReplicas, maxReplicas int32) (replicas int32, active string, matched bool, err error) {
	if minReplicas < 0 || maxReplicas < minReplicas {
		return 0, "", false, fmt.Errorf("invalid replica bounds: min=%d max=%d", minReplicas, maxReplicas)
	}

	for _, s := range schedules {
		expr, compileErr := Compile(s.Cron)
		if compileErr != nil {
			return 0, "", false, fmt.Errorf("schedule %q: %w", s.Name, compileErr)
		}
		if expr.Match(now) {
			return clamp(s.Replicas, minReplicas, maxReplicas), s.Name, true, nil
		}
	}

	return 0, "", false, nil
}

func clamp(value, lo, hi int32) int32 {
	if value < lo {
		return lo
	}
	if value > hi {
		return hi
	}
	return value
}
