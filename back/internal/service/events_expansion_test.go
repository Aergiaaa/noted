package service

import (
	"context"
	"slices"
	"testing"
	"time"
)

func occurrenceDates(events []Event) []string {
	var dates []string
	for _, event := range events {
		if event.OccurrenceDate != nil {
			dates = append(dates, *event.OccurrenceDate)
		}
	}

	return dates
}

func TestEventService_list_expandsWeeklyAcrossRange(t *testing.T) {
	svc, _ := newTestEventService(t)
	set := seedEventScheduleSet(t, svc, "Fall")
	in := recurringInput(t, set.ID)
	in.RecurInterval = 1
	master, err := svc.Create(context.Background(), in)
	if err != nil {
		t.Fatalf("seed master: %v", err)
	}

	events, err := svc.List(context.Background(),
		mustTime(t, "2026-10-01T00:00:00Z"), mustTime(t, "2026-11-01T00:00:00Z"))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"2026-10-02", "2026-10-09", "2026-10-16", "2026-10-23", "2026-10-30"}
	if got := occurrenceDates(events); !slices.Equal(got, want) {
		t.Fatalf("dates = %v, want %v", got, want)
	}
	for _, event := range events {
		if event.ID != master.ID {
			t.Errorf("ID = %s, want the master id %s", event.ID, master.ID)
		}
		starts, err := parseStored(event.StartsAt)
		if err != nil {
			t.Fatalf("parse occurrence start: %v", err)
		}
		if starts.In(time.Local).Hour() != 14 {
			t.Errorf("local start hour = %d, want 14", starts.In(time.Local).Hour())
		}
	}
}

func TestEventService_list_biweeklyRespectsInterval(t *testing.T) {
	svc, _ := newTestEventService(t)
	set := seedEventScheduleSet(t, svc, "Fall")
	in := recurringInput(t, set.ID) // interval 2, Fridays
	if _, err := svc.Create(context.Background(), in); err != nil {
		t.Fatalf("seed master: %v", err)
	}

	events, err := svc.List(context.Background(),
		mustTime(t, "2026-10-01T00:00:00Z"), mustTime(t, "2026-11-01T00:00:00Z"))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"2026-10-02", "2026-10-16", "2026-10-30"}
	if got := occurrenceDates(events); !slices.Equal(got, want) {
		t.Fatalf("dates = %v, want %v", got, want)
	}
}

func TestEventService_list_monthlySkipsInvalidDays(t *testing.T) {
	svc, _ := newTestEventService(t)
	set, err := NewScheduleSetService(svc.q).Create(context.Background(), ScheduleSetInput{
		Name:       "Rent year",
		StartsOn:   "2026-01-01",
		EndsOn:     "2026-06-30",
		ColorToken: 0,
	})
	if err != nil {
		t.Fatalf("seed set: %v", err)
	}
	if _, err := svc.Create(context.Background(), EventInput{
		Title:          "Rent",
		StartsAt:       mustTime(t, "2026-01-31T09:00:00Z"),
		EndsAt:         mustTime(t, "2026-01-31T10:00:00Z"),
		ScheduleSetID:  set.ID,
		RecurFreq:      RECUR_MONTHLY,
		RecurInterval:  1,
		RecurDays:      []int{31},
		RecurStartTime: "09:00",
		RecurEndTime:   "10:00",
	}); err != nil {
		t.Fatalf("seed master: %v", err)
	}

	events, err := svc.List(context.Background(),
		mustTime(t, "2026-01-01T00:00:00Z"), mustTime(t, "2026-07-01T00:00:00Z"))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"2026-01-31", "2026-03-31", "2026-05-31"}
	if got := occurrenceDates(events); !slices.Equal(got, want) {
		t.Fatalf("dates = %v, want %v", got, want)
	}
}

func TestEventService_list_exceptionSuppressesOccurrence(t *testing.T) {
	svc, _ := newTestEventService(t)
	ctx := context.Background()
	set := seedEventScheduleSet(t, svc, "Fall")
	in := recurringInput(t, set.ID)
	in.RecurInterval = 1
	master, err := svc.Create(ctx, in)
	if err != nil {
		t.Fatalf("seed master: %v", err)
	}
	exception, err := svc.Create(ctx, EventInput{
		Title:         "Calc 2 (moved)",
		StartsAt:      mustTime(t, "2026-10-09T14:00:00Z"),
		EndsAt:        mustTime(t, "2026-10-09T17:00:00Z"),
		ScheduleSetID: set.ID,
		MasterEventID: master.ID,
	})
	if err != nil {
		t.Fatalf("seed exception: %v", err)
	}
	from := mustTime(t, "2026-10-01T00:00:00Z")
	to := mustTime(t, "2026-11-01T00:00:00Z")

	events, err := svc.List(ctx, from, to)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"2026-10-02", "2026-10-16", "2026-10-23", "2026-10-30"}
	if got := occurrenceDates(events); !slices.Equal(got, want) {
		t.Fatalf("dates = %v, want %v", got, want)
	}
	if !hasEventID(events, exception.ID) {
		t.Fatalf("events = %+v, want the detached exception kept", events)
	}

	if err := svc.Delete(ctx, exception.ID); err != nil {
		t.Fatalf("delete exception: %v", err)
	}
	events, err = svc.List(ctx, from, to)
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	want = []string{"2026-10-02", "2026-10-09", "2026-10-16", "2026-10-23", "2026-10-30"}
	if got := occurrenceDates(events); !slices.Equal(got, want) {
		t.Fatalf("dates after delete = %v, want %v", got, want)
	}

	if _, err := svc.Restore(ctx, exception.ID); err != nil {
		t.Fatalf("restore exception: %v", err)
	}
	events, err = svc.List(ctx, from, to)
	if err != nil {
		t.Fatalf("List after restore: %v", err)
	}
	if got := occurrenceDates(events); slices.Contains(got, "2026-10-09") {
		t.Fatalf("dates after restore = %v, want Oct 9 suppressed again", got)
	}
}

func hasEventID(events []Event, id string) bool {
	for _, event := range events {
		if event.ID == id {
			return true
		}
	}

	return false
}

func TestEventService_list_trashedSetHidesMembers(t *testing.T) {
	svc, _ := newTestEventService(t)
	ctx := context.Background()
	set := seedEventScheduleSet(t, svc, "Fall")
	in := recurringInput(t, set.ID)
	if _, err := svc.Create(ctx, in); err != nil {
		t.Fatalf("seed master: %v", err)
	}
	singularInput := validInput(t)
	singularInput.StartsAt = mustTime(t, "2026-10-14T09:00:00Z")
	singularInput.EndsAt = mustTime(t, "2026-10-14T10:00:00Z")
	singularInput.ScheduleSetID = set.ID
	singular, err := svc.Create(ctx, singularInput)
	if err != nil {
		t.Fatalf("seed singular: %v", err)
	}
	from := mustTime(t, "2026-10-01T00:00:00Z")
	to := mustTime(t, "2026-11-01T00:00:00Z")

	if err := NewScheduleSetService(svc.q).Delete(ctx, set.ID); err != nil {
		t.Fatalf("trash set: %v", err)
	}
	events, err := svc.List(ctx, from, to)
	if err != nil {
		t.Fatalf("List with trashed set: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("events = %+v, want none while the set is trashed", events)
	}

	if _, err := NewScheduleSetService(svc.q).Restore(ctx, set.ID); err != nil {
		t.Fatalf("restore set: %v", err)
	}
	events, err = svc.List(ctx, from, to)
	if err != nil {
		t.Fatalf("List after restore: %v", err)
	}
	if len(occurrenceDates(events)) != 3 || !hasEventID(events, singular.ID) {
		t.Fatalf("events = %+v, want three occurrences plus the singular member", events)
	}
}

func TestEventService_list_corruptRowsAreSkipped(t *testing.T) {
	svc, db := newTestEventService(t)
	ctx := context.Background()
	set := seedEventScheduleSet(t, svc, "Fall")
	in := recurringInput(t, set.ID)
	in.RecurInterval = 1
	master, err := svc.Create(ctx, in)
	if err != nil {
		t.Fatalf("seed master: %v", err)
	}
	exception, err := svc.Create(ctx, EventInput{
		Title:         "Calc 2 (moved)",
		StartsAt:      mustTime(t, "2026-10-09T14:00:00Z"),
		EndsAt:        mustTime(t, "2026-10-09T17:00:00Z"),
		ScheduleSetID: set.ID,
		MasterEventID: master.ID,
	})
	if err != nil {
		t.Fatalf("seed exception: %v", err)
	}
	from := mustTime(t, "2026-10-01T00:00:00Z")
	to := mustTime(t, "2026-11-01T00:00:00Z")

	if _, err := db.Exec(`UPDATE events SET starts_at = 'not-a-time' WHERE id = ?`, master.ID); err != nil {
		t.Fatalf("corrupt master: %v", err)
	}
	events, err := svc.List(ctx, from, to)
	if err != nil {
		t.Fatalf("List with corrupt master: %v", err)
	}
	if got := occurrenceDates(events); len(got) != 0 {
		t.Fatalf("occurrences = %v, want none for a corrupt master", got)
	}

	if _, err := db.Exec(`UPDATE events SET starts_at = ? WHERE id = ?`, "2026-09-04T14:00:00Z", master.ID); err != nil {
		t.Fatalf("repair master: %v", err)
	}
	if _, err := db.Exec(`UPDATE events SET starts_at = ? WHERE id = ?`, "2026-10-09T14:00:00+99:99", exception.ID); err != nil {
		t.Fatalf("corrupt exception: %v", err)
	}
	events, err = svc.List(ctx, from, to)
	if err != nil {
		t.Fatalf("List with corrupt exception: %v", err)
	}
	if got := occurrenceDates(events); len(got) != 5 {
		t.Fatalf("occurrences = %v, want all five Fridays (no suppression)", got)
	}
}

func TestEventService_list_sameStart_ordersByID(t *testing.T) {
	svc, _ := newTestEventService(t)
	ctx := context.Background()
	starts := mustTime(t, "2026-10-14T09:00:00Z")
	ends := mustTime(t, "2026-10-14T10:00:00Z")
	first, err := svc.Create(ctx, EventInput{Title: "A", StartsAt: starts, EndsAt: ends})
	if err != nil {
		t.Fatalf("seed first: %v", err)
	}
	second, err := svc.Create(ctx, EventInput{Title: "B", StartsAt: starts, EndsAt: ends})
	if err != nil {
		t.Fatalf("seed second: %v", err)
	}

	events, err := svc.List(ctx, mustTime(t, "2026-10-01T00:00:00Z"), mustTime(t, "2026-11-01T00:00:00Z"))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("events = %+v, want both same-start rows", events)
	}
	want := []string{first.ID, second.ID}
	slices.Sort(want)
	if got := []string{events[0].ID, events[1].ID}; !slices.Equal(got, want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
}

func TestEventService_list_setsDBError(t *testing.T) {
	svc, db := newTestEventService(t)
	mustExec(t, db, `DROP TABLE schedule_sets`)

	if _, err := svc.List(context.Background(),
		mustTime(t, "2026-10-01T00:00:00Z"), mustTime(t, "2026-11-01T00:00:00Z")); err == nil {
		t.Fatal("List = nil, want the schedule-set read error")
	}
}

func TestEventService_list_eventsDBError(t *testing.T) {
	svc, db := newTestEventService(t)
	mustExec(t, db, `DROP TABLE events`)

	if _, err := svc.List(context.Background(),
		mustTime(t, "2026-10-01T00:00:00Z"), mustTime(t, "2026-11-01T00:00:00Z")); err == nil {
		t.Fatal("List = nil, want the event read error")
	}
}
