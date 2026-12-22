package service

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// Recurrence frequencies and interval bounds
// (PLAN-calendar-schedule-sets.md). One frequency per event; interval N
// means every N weeks or months.
const (
	RECUR_WEEKLY  = "weekly"
	RECUR_MONTHLY = "monthly"

	RECUR_INTERVAL_MIN = 1
	RECUR_INTERVAL_MAX = 3
)

const (
	DATE_FORMAT  = "2006-01-02"
	CLOCK_FORMAT = "15:04"
)

// RecurrenceRule is the pure input to occurrence expansion: the master's
// anchor instant plus the stored rule fields. Days is the parsed
// recur_days list (ISO weekdays 1..7 for weekly, days-of-month for
// monthly).
type RecurrenceRule struct {
	Freq      string
	Interval  int
	Days      []int
	StartsAt  time.Time
	StartTime string
	EndTime   string
}

// Occurrence is one expanded firing: a local start/end instant on a
// calendar date matched by the rule.
type Occurrence struct {
	StartsAt time.Time
	EndsAt   time.Time
}

// expandRecurrence returns every firing in the intersection of the set's
// date interval, the requested [from, to] instants, and the rule. Weekly
// anchoring is the Monday-start week containing the master's start;
// monthly anchoring is its month. Invalid monthly days (31 in February)
// are skipped, never clamped. A malformed rule yields no occurrences.
func expandRecurrence(rule RecurrenceRule, setStartsOn, setEndsOn string, from, to time.Time, loc *time.Location) []Occurrence {
	startClock, err := time.Parse(CLOCK_FORMAT, rule.StartTime)
	if err != nil {
		return nil
	}
	endClock, err := time.Parse(CLOCK_FORMAT, rule.EndTime)
	if err != nil {
		return nil
	}
	if rule.Freq != RECUR_WEEKLY && rule.Freq != RECUR_MONTHLY {
		return nil
	}
	if rule.Interval < RECUR_INTERVAL_MIN || len(rule.Days) == 0 {
		return nil
	}
	setStart, err := time.ParseInLocation(DATE_FORMAT, setStartsOn, loc)
	if err != nil {
		return nil
	}
	setEnd, err := time.ParseInLocation(DATE_FORMAT, setEndsOn, loc)
	if err != nil {
		return nil
	}
	if setEnd.Before(setStart) || to.Before(from) {
		return nil
	}

	anchor := civilDay(rule.StartsAt.In(loc))
	first := civilDay(setStart)
	if candidate := civilDay(from.In(loc)); candidate.After(first) {
		first = candidate
	}
	if first.Before(anchor) {
		first = anchor
	}
	last := civilDay(setEnd)
	if candidate := civilDay(to.In(loc)); candidate.Before(last) {
		last = candidate
	}

	startHour, startMinute := startClock.Hour(), startClock.Minute()
	endHour, endMinute := endClock.Hour(), endClock.Minute()

	var occurrences []Occurrence
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		if !rule.matches(day, anchor) {
			continue
		}
		occurrence := Occurrence{
			StartsAt: time.Date(day.Year(), day.Month(), day.Day(), startHour, startMinute, 0, 0, loc),
			EndsAt:   time.Date(day.Year(), day.Month(), day.Day(), endHour, endMinute, 0, 0, loc),
		}
		if occurrence.StartsAt.Before(to) && occurrence.EndsAt.After(from) {
			occurrences = append(occurrences, occurrence)
		}
	}

	return occurrences
}

// matches: weekly checks the weekday mask plus the interval against the
// anchor's Monday-week; monthly checks the day-of-month list plus the
// interval against the anchor's month. day is never before anchor.
func (r RecurrenceRule) matches(day, anchor time.Time) bool {
	if r.Freq == RECUR_WEEKLY {
		if !containsInt(r.Days, isoWeekday(day)) {
			return false
		}
		weeks := daysBetween(mondayOf(anchor), mondayOf(day)) / 7

		return weeks%r.Interval == 0
	}
	if !containsInt(r.Days, day.Day()) {
		return false
	}
	months := (day.Year()-anchor.Year())*12 + int(day.Month()-anchor.Month())

	return months%r.Interval == 0
}

// civilDay: the calendar date of t as a UTC midnight, so day arithmetic
// and week/month distances are DST-proof.
func civilDay(t time.Time) time.Time {
	year, month, day := t.Date()

	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func daysBetween(a, b time.Time) int {
	return int(b.Sub(a) / (24 * time.Hour))
}

func mondayOf(day time.Time) time.Time {
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}

func isoWeekday(day time.Time) int {
	if day.Weekday() == time.Sunday {
		return 7
	}

	return int(day.Weekday())
}

func containsInt(values []int, target int) bool {
	return slices.Contains(values, target)
}

// normalizeDays makes the request order irrelevant: sorted and deduped.
// Empty stays nil so the stored column is NULL, not "".
func normalizeDays(days []int) []int {
	if len(days) == 0 {
		return nil
	}

	normalized := slices.Clone(days)
	slices.Sort(normalized)

	return slices.Compact(normalized)
}

// formatRecurDays renders the stored comma list ("1,3,5"); nil is "" so
// the write boundary can turn it into SQL NULL.
func formatRecurDays(days []int) string {
	if len(days) == 0 {
		return ""
	}

	parts := make([]string, len(days))
	for i, day := range days {
		parts[i] = strconv.Itoa(day)
	}

	return strings.Join(parts, ",")
}

// parseRecurDays reads the stored comma list back into ints. A malformed
// column (only a hand edit can cause one) yields nil rather than an error:
// the event still renders, just without a recurrence rule.
func parseRecurDays(stored *string) []int {
	if stored == nil || *stored == "" {
		return nil
	}

	parts := strings.Split(*stored, ",")
	days := make([]int, len(parts))
	for i, part := range parts {
		day, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return nil
		}
		days[i] = day
	}

	return days
}

// parseClock enforces the API's exact HH:MM shape (time.Parse accepts
// "9:00", the contract does not) and returns the minute-of-day for range
// comparison.
func parseClock(s string) (minuteOfDay int, ok bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}

	hour, err := strconv.Atoi(s[0:2])
	if err != nil || hour < 0 || hour > 23 {
		return 0, false
	}
	minute, err := strconv.Atoi(s[3:5])
	if err != nil || minute < 0 || minute > 59 {
		return 0, false
	}

	return hour*60 + minute, true
}
