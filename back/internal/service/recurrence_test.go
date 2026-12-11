package service

import (
	"slices"
	"testing"
	"time"

	_ "time/tzdata"
)

func occurrenceDays(occurrences []Occurrence) []string {
	days := make([]string, len(occurrences))
	for i, occurrence := range occurrences {
		days[i] = occurrence.StartsAt.Format(DATE_FORMAT)
	}

	return days
}

func TestExpandRecurrence_weeklyIntervals(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		interval int
		want     []string
	}{
		{name: "weekly", interval: 1, want: []string{"2026-09-07", "2026-09-14", "2026-09-21", "2026-09-28"}},
		{name: "biweekly", interval: 2, want: []string{"2026-09-07", "2026-09-21"}},
		{name: "every three weeks", interval: 3, want: []string{"2026-09-07", "2026-09-28"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rule := RecurrenceRule{
				Freq:      RECUR_WEEKLY,
				Interval:  tc.interval,
				Days:      []int{1},
				StartsAt:  mustTime(t, "2026-09-07T09:00:00Z"),
				StartTime: "09:00",
				EndTime:   "10:00",
			}
			got := occurrenceDays(expandRecurrence(
				rule, "2026-09-01", "2026-09-30",
				mustTime(t, "2026-09-01T00:00:00Z"), mustTime(t, "2026-10-01T00:00:00Z"),
				time.UTC,
			))
			if !slices.Equal(got, tc.want) {
				t.Fatalf("days = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestExpandRecurrence_weeklyMask(t *testing.T) {
	t.Parallel()
	rule := RecurrenceRule{
		Freq:      RECUR_WEEKLY,
		Interval:  1,
		Days:      []int{1, 3, 5},
		StartsAt:  mustTime(t, "2026-09-02T09:00:00Z"),
		StartTime: "09:00",
		EndTime:   "10:00",
	}
	want := []string{
		"2026-09-02", "2026-09-04", "2026-09-07", "2026-09-09", "2026-09-11",
		"2026-09-14", "2026-09-16", "2026-09-18", "2026-09-21", "2026-09-23",
		"2026-09-25", "2026-09-28", "2026-09-30",
	}
	got := occurrenceDays(expandRecurrence(
		rule, "2026-09-01", "2026-09-30",
		mustTime(t, "2026-09-01T00:00:00Z"), mustTime(t, "2026-10-01T00:00:00Z"),
		time.UTC,
	))
	if !slices.Equal(got, want) {
		t.Fatalf("days = %v, want %v", got, want)
	}
}

func TestExpandRecurrence_sundayUsesIsoSeven(t *testing.T) {
	t.Parallel()
	rule := RecurrenceRule{
		Freq:      RECUR_WEEKLY,
		Interval:  1,
		Days:      []int{7},
		StartsAt:  mustTime(t, "2026-09-06T09:00:00Z"),
		StartTime: "09:00",
		EndTime:   "10:00",
	}
	want := []string{"2026-09-06", "2026-09-13", "2026-09-20", "2026-09-27"}
	got := occurrenceDays(expandRecurrence(
		rule, "2026-09-01", "2026-09-30",
		mustTime(t, "2026-09-01T00:00:00Z"), mustTime(t, "2026-10-01T00:00:00Z"),
		time.UTC,
	))
	if !slices.Equal(got, want) {
		t.Fatalf("days = %v, want %v", got, want)
	}
}

func TestExpandRecurrence_monthlyIntervals(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		interval int
		want     []string
	}{
		{
			name:     "monthly",
			interval: 1,
			want: []string{
				"2026-01-15", "2026-01-31", "2026-02-01", "2026-02-15",
				"2026-03-01", "2026-03-15", "2026-03-31", "2026-04-01",
				"2026-04-15", "2026-05-01", "2026-05-15", "2026-05-31",
				"2026-06-01", "2026-06-15",
			},
		},
		{
			name:     "bimonthly",
			interval: 2,
			want: []string{
				"2026-01-15", "2026-01-31", "2026-03-01", "2026-03-15",
				"2026-03-31", "2026-05-01", "2026-05-15", "2026-05-31",
			},
		},
		{
			name:     "quarterly",
			interval: 3,
			want:     []string{"2026-01-15", "2026-01-31", "2026-04-01", "2026-04-15"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rule := RecurrenceRule{
				Freq:      RECUR_MONTHLY,
				Interval:  tc.interval,
				Days:      []int{1, 15, 31},
				StartsAt:  mustTime(t, "2026-01-15T09:00:00Z"),
				StartTime: "09:00",
				EndTime:   "10:00",
			}
			got := occurrenceDays(expandRecurrence(
				rule, "2026-01-01", "2026-06-30",
				mustTime(t, "2026-01-01T00:00:00Z"), mustTime(t, "2026-07-01T00:00:00Z"),
				time.UTC,
			))
			if !slices.Equal(got, tc.want) {
				t.Fatalf("days = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestExpandRecurrence_monthlySkipsInvalidDays(t *testing.T) {
	t.Parallel()
	rule := RecurrenceRule{
		Freq:      RECUR_MONTHLY,
		Interval:  1,
		Days:      []int{31},
		StartsAt:  mustTime(t, "2026-01-31T09:00:00Z"),
		StartTime: "09:00",
		EndTime:   "10:00",
	}
	want := []string{"2026-01-31", "2026-03-31", "2026-05-31"}
	got := occurrenceDays(expandRecurrence(
		rule, "2026-01-01", "2026-05-31",
		mustTime(t, "2026-01-01T00:00:00Z"), mustTime(t, "2026-06-01T00:00:00Z"),
		time.UTC,
	))
	if !slices.Equal(got, want) {
		t.Fatalf("days = %v, want %v", got, want)
	}
}

func TestExpandRecurrence_anchorClampsSeriesStart(t *testing.T) {
	t.Parallel()
	rule := RecurrenceRule{
		Freq:      RECUR_WEEKLY,
		Interval:  1,
		Days:      []int{1},
		StartsAt:  mustTime(t, "2026-09-21T09:00:00Z"),
		StartTime: "09:00",
		EndTime:   "10:00",
	}
	want := []string{"2026-09-21", "2026-09-28"}
	got := occurrenceDays(expandRecurrence(
		rule, "2026-09-01", "2026-09-30",
		mustTime(t, "2026-09-01T00:00:00Z"), mustTime(t, "2026-10-01T00:00:00Z"),
		time.UTC,
	))
	if !slices.Equal(got, want) {
		t.Fatalf("days = %v, want %v", got, want)
	}
}

func TestExpandRecurrence_setBoundsAreInclusive(t *testing.T) {
	t.Parallel()
	rule := RecurrenceRule{
		Freq:      RECUR_WEEKLY,
		Interval:  1,
		Days:      []int{1},
		StartsAt:  mustTime(t, "2026-09-07T09:00:00Z"),
		StartTime: "09:00",
		EndTime:   "10:00",
	}
	want := []string{"2026-09-07", "2026-09-14", "2026-09-21"}
	got := occurrenceDays(expandRecurrence(
		rule, "2026-09-07", "2026-09-21",
		mustTime(t, "2026-09-01T00:00:00Z"), mustTime(t, "2026-10-01T00:00:00Z"),
		time.UTC,
	))
	if !slices.Equal(got, want) {
		t.Fatalf("days = %v, want %v", got, want)
	}
}

func TestExpandRecurrence_rangeOverlap(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		from string
		to   string
		want []string
	}{
		{
			name: "whole days",
			from: "2026-09-14T00:00:00Z",
			to:   "2026-09-15T00:00:00Z",
			want: []string{"2026-09-14"},
		},
		{
			name: "from inside the occurrence",
			from: "2026-09-14T09:30:00Z",
			to:   "2026-09-14T09:45:00Z",
			want: []string{"2026-09-14"},
		},
		{
			name: "from equals occurrence end",
			from: "2026-09-14T10:00:00Z",
			to:   "2026-09-14T23:00:00Z",
			want: nil,
		},
		{
			name: "to equals occurrence start",
			from: "2026-09-01T00:00:00Z",
			to:   "2026-09-14T09:00:00Z",
			want: []string{"2026-09-07"},
		},
	}

	rule := RecurrenceRule{
		Freq:      RECUR_WEEKLY,
		Interval:  1,
		Days:      []int{1},
		StartsAt:  mustTime(t, "2026-09-07T09:00:00Z"),
		StartTime: "09:00",
		EndTime:   "10:00",
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := occurrenceDays(expandRecurrence(
				rule, "2026-09-07", "2026-09-20",
				mustTime(t, tc.from), mustTime(t, tc.to),
				time.UTC,
			))
			if !slices.Equal(got, tc.want) {
				t.Fatalf("days = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestExpandRecurrence_dstKeepsWallClock(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}

	rule := RecurrenceRule{
		Freq:      RECUR_WEEKLY,
		Interval:  1,
		Days:      []int{5},
		StartsAt:  mustTime(t, "2026-03-06T14:00:00Z"),
		StartTime: "09:00",
		EndTime:   "10:00",
	}
	occurrences := expandRecurrence(
		rule, "2026-03-01", "2026-03-31",
		mustTime(t, "2026-03-01T00:00:00Z"), mustTime(t, "2026-04-01T00:00:00Z"),
		loc,
	)
	want := []string{"2026-03-06", "2026-03-13", "2026-03-20", "2026-03-27"}
	if got := occurrenceDays(occurrences); !slices.Equal(got, want) {
		t.Fatalf("days = %v, want %v", got, want)
	}
	for i, occurrence := range occurrences {
		local := occurrence.StartsAt.In(loc)
		if local.Hour() != 9 || local.Minute() != 0 {
			t.Fatalf("occurrence %d local time = %s, want 09:00", i, local)
		}
	}
	if got := occurrences[0].StartsAt.UTC().Hour(); got != 14 {
		t.Fatalf("first UTC hour = %d, want 14 (EST)", got)
	}
	if got := occurrences[1].StartsAt.UTC().Hour(); got != 13 {
		t.Fatalf("second UTC hour = %d, want 13 (EDT)", got)
	}
}

func TestExpandRecurrence_malformedRuleReturnsNil(t *testing.T) {
	t.Parallel()

	valid := RecurrenceRule{
		Freq:      RECUR_WEEKLY,
		Interval:  1,
		Days:      []int{1},
		StartsAt:  mustTime(t, "2026-09-07T09:00:00Z"),
		StartTime: "09:00",
		EndTime:   "10:00",
	}
	from := mustTime(t, "2026-09-01T00:00:00Z")
	to := mustTime(t, "2026-10-01T00:00:00Z")

	cases := []struct {
		name    string
		rule    RecurrenceRule
		setFrom string
		setTo   string
		from    time.Time
		to      time.Time
	}{
		{name: "bad start time", rule: withRule(valid, func(r *RecurrenceRule) { r.StartTime = "nope" }), setFrom: "2026-09-01", setTo: "2026-09-30", from: from, to: to},
		{name: "bad end time", rule: withRule(valid, func(r *RecurrenceRule) { r.EndTime = "nope" }), setFrom: "2026-09-01", setTo: "2026-09-30", from: from, to: to},
		{name: "unknown frequency", rule: withRule(valid, func(r *RecurrenceRule) { r.Freq = "daily" }), setFrom: "2026-09-01", setTo: "2026-09-30", from: from, to: to},
		{name: "interval below one", rule: withRule(valid, func(r *RecurrenceRule) { r.Interval = 0 }), setFrom: "2026-09-01", setTo: "2026-09-30", from: from, to: to},
		{name: "no days", rule: withRule(valid, func(r *RecurrenceRule) { r.Days = nil }), setFrom: "2026-09-01", setTo: "2026-09-30", from: from, to: to},
		{name: "bad set start", rule: valid, setFrom: "09/01/2026", setTo: "2026-09-30", from: from, to: to},
		{name: "bad set end", rule: valid, setFrom: "2026-09-01", setTo: "09/30/2026", from: from, to: to},
		{name: "set end before start", rule: valid, setFrom: "2026-09-30", setTo: "2026-09-01", from: from, to: to},
		{name: "range inverted", rule: valid, setFrom: "2026-09-01", setTo: "2026-09-30", from: to, to: from},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := expandRecurrence(tc.rule, tc.setFrom, tc.setTo, tc.from, tc.to, time.UTC); got != nil {
				t.Fatalf("occurrences = %v, want nil", got)
			}
		})
	}
}

func withRule(rule RecurrenceRule, mutate func(*RecurrenceRule)) RecurrenceRule {
	mutate(&rule)

	return rule
}
