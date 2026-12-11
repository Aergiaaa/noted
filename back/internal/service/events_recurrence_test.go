package service

import (
	"context"
	"slices"
	"testing"
)

// seedEventScheduleSet creates the container the recurrence tests hang
// their events on.
func seedEventScheduleSet(t *testing.T, svc *EventService, name string) ScheduleSet {
	t.Helper()
	set, err := NewScheduleSetService(svc.q).Create(context.Background(), ScheduleSetInput{
		Name:       name,
		StartsOn:   "2026-09-01",
		EndsOn:     "2026-12-20",
		ColorToken: 1,
	})
	if err != nil {
		t.Fatalf("seed schedule set %q: %v", name, err)
	}

	return set
}

func recurringInput(t *testing.T, setID string) EventInput {
	t.Helper()

	return EventInput{
		Title:          "Calc 2",
		StartsAt:       mustTime(t, "2026-09-04T14:00:00Z"),
		EndsAt:         mustTime(t, "2026-09-04T17:00:00Z"),
		ScheduleSetID:  setID,
		RecurFreq:      RECUR_WEEKLY,
		RecurInterval:  2,
		RecurDays:      []int{5},
		RecurStartTime: "14:00",
		RecurEndTime:   "17:00",
	}
}

func TestEventService_createRecurring_persistsNormalizedRule(t *testing.T) {
	svc, _ := newTestEventService(t)
	set := seedEventScheduleSet(t, svc, "Fall")

	in := recurringInput(t, set.ID)
	in.RecurInterval = 0
	in.RecurDays = []int{5, 1, 5}

	created, err := svc.Create(context.Background(), in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ScheduleSetID == nil || *created.ScheduleSetID != set.ID {
		t.Errorf("ScheduleSetID = %v, want %s", created.ScheduleSetID, set.ID)
	}
	if created.RecurFreq == nil || *created.RecurFreq != RECUR_WEEKLY {
		t.Errorf("RecurFreq = %v, want weekly", created.RecurFreq)
	}
	if created.RecurInterval != RECUR_INTERVAL_MIN {
		t.Errorf("RecurInterval = %d, want the default %d", created.RecurInterval, RECUR_INTERVAL_MIN)
	}
	if !slices.Equal(created.RecurDays, []int{1, 5}) {
		t.Errorf("RecurDays = %v, want sorted [1 5]", created.RecurDays)
	}
	if created.RecurStartTime == nil || *created.RecurStartTime != "14:00" ||
		created.RecurEndTime == nil || *created.RecurEndTime != "17:00" {
		t.Errorf("times = %v/%v, want 14:00/17:00", created.RecurStartTime, created.RecurEndTime)
	}
	if created.MasterEventID != nil || created.OccurrenceDate != nil {
		t.Errorf("MasterEventID/OccurrenceDate = %v/%v, want nil/nil", created.MasterEventID, created.OccurrenceDate)
	}

	row, err := svc.q.GetEvent(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("re-read: %v", err)
	}
	if row.RecurDays == nil || *row.RecurDays != "1,5" {
		t.Errorf("stored recur_days = %v, want \"1,5\"", row.RecurDays)
	}
}

func TestEventService_createMonthly_persistsRule(t *testing.T) {
	svc, _ := newTestEventService(t)
	set := seedEventScheduleSet(t, svc, "Fall")

	in := recurringInput(t, set.ID)
	in.RecurFreq = RECUR_MONTHLY
	in.RecurInterval = 3
	in.RecurDays = []int{31, 1, 15}

	created, err := svc.Create(context.Background(), in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.RecurFreq == nil || *created.RecurFreq != RECUR_MONTHLY || created.RecurInterval != 3 {
		t.Errorf("rule = %v/%d, want monthly/3", created.RecurFreq, created.RecurInterval)
	}
	if !slices.Equal(created.RecurDays, []int{1, 15, 31}) {
		t.Errorf("RecurDays = %v, want [1 15 31]", created.RecurDays)
	}
}

func TestEventService_createSingularInSet_normalizesNoRule(t *testing.T) {
	svc, _ := newTestEventService(t)
	set := seedEventScheduleSet(t, svc, "Fall")

	in := validInput(t)
	in.ScheduleSetID = set.ID

	created, err := svc.Create(context.Background(), in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.RecurFreq != nil || len(created.RecurDays) != 0 || created.RecurStartTime != nil || created.RecurEndTime != nil {
		t.Errorf("rule fields = %v/%v/%v/%v, want all empty",
			created.RecurFreq, created.RecurDays, created.RecurStartTime, created.RecurEndTime)
	}
	if created.RecurInterval != RECUR_INTERVAL_MIN {
		t.Errorf("RecurInterval = %d, want %d", created.RecurInterval, RECUR_INTERVAL_MIN)
	}
	if created.ScheduleSetID == nil || *created.ScheduleSetID != set.ID {
		t.Errorf("ScheduleSetID = %v, want %s", created.ScheduleSetID, set.ID)
	}
}

func TestEventService_createRecurring_validationMatrix(t *testing.T) {
	svc, _ := newTestEventService(t)
	ctx := context.Background()
	set := seedEventScheduleSet(t, svc, "Fall")
	other := seedEventScheduleSet(t, svc, "Spring")
	trashed := seedEventScheduleSet(t, svc, "Old")
	if err := NewScheduleSetService(svc.q).Delete(ctx, trashed.ID); err != nil {
		t.Fatalf("trash set: %v", err)
	}

	master, err := svc.Create(ctx, recurringInput(t, set.ID))
	if err != nil {
		t.Fatalf("seed master: %v", err)
	}
	singular, err := svc.Create(ctx, validInput(t))
	if err != nil {
		t.Fatalf("seed singular: %v", err)
	}

	exception := func() EventInput {
		in := recurringInput(t, set.ID)
		in.RecurFreq = ""
		in.RecurDays = nil
		in.RecurStartTime = ""
		in.RecurEndTime = ""
		in.MasterEventID = master.ID

		return in
	}

	cases := []struct {
		name  string
		in    func() EventInput
		field string
		want  string
	}{
		{
			name:  "missing set",
			in:    func() EventInput { in := recurringInput(t, ""); return in },
			field: "schedule_set_id",
			want:  "required for a recurring event",
		},
		{
			name:  "unknown set",
			in:    func() EventInput { in := recurringInput(t, "set_missing"); return in },
			field: "schedule_set_id",
			want:  "unknown schedule set",
		},
		{
			name:  "trashed set",
			in:    func() EventInput { in := recurringInput(t, trashed.ID); return in },
			field: "schedule_set_id",
			want:  "unknown schedule set",
		},
		{
			name:  "unknown frequency",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurFreq = "daily"; return in },
			field: "recur_freq",
			want:  "must be weekly or monthly",
		},
		{
			name:  "interval above three",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurInterval = 4; return in },
			field: "recur_interval",
			want:  "must be between 1 and 3",
		},
		{
			name:  "interval below one",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurInterval = -1; return in },
			field: "recur_interval",
			want:  "must be between 1 and 3",
		},
		{
			name:  "weekly day zero",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurDays = []int{0}; return in },
			field: "recur_days",
			want:  "days must be between 1 and 7",
		},
		{
			name:  "weekly day eight",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurDays = []int{8}; return in },
			field: "recur_days",
			want:  "days must be between 1 and 7",
		},
		{
			name: "monthly day thirty-two",
			in: func() EventInput {
				in := recurringInput(t, set.ID)
				in.RecurFreq = RECUR_MONTHLY
				in.RecurDays = []int{32}
				return in
			},
			field: "recur_days",
			want:  "days must be between 1 and 31",
		},
		{
			name:  "no days",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurDays = nil; return in },
			field: "recur_days",
			want:  "required",
		},
		{
			name:  "loose start clock",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurStartTime = "9:00"; return in },
			field: "recur_start_time",
			want:  "required HH:MM",
		},
		{
			name:  "missing colon",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurStartTime = "14-00"; return in },
			field: "recur_start_time",
			want:  "required HH:MM",
		},
		{
			name:  "non-digit hour",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurStartTime = "ab:00"; return in },
			field: "recur_start_time",
			want:  "required HH:MM",
		},
		{
			name:  "hour out of range",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurEndTime = "24:00"; return in },
			field: "recur_end_time",
			want:  "required HH:MM",
		},
		{
			name:  "minute out of range",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurEndTime = "14:60"; return in },
			field: "recur_end_time",
			want:  "required HH:MM",
		},
		{
			name:  "end equals start",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurEndTime = "14:00"; return in },
			field: "recur_end_time",
			want:  "must be after recur_start_time",
		},
		{
			name:  "end before start",
			in:    func() EventInput { in := recurringInput(t, set.ID); in.RecurEndTime = "13:00"; return in },
			field: "recur_end_time",
			want:  "must be after recur_start_time",
		},
		{
			name:  "unknown master",
			in:    func() EventInput { in := exception(); in.MasterEventID = "ev_missing"; return in },
			field: "master_event_id",
			want:  "unknown event",
		},
		{
			name:  "singular master",
			in:    func() EventInput { in := exception(); in.MasterEventID = singular.ID; return in },
			field: "master_event_id",
			want:  "master is not recurring",
		},
		{
			name:  "master in another set",
			in:    func() EventInput { in := exception(); in.ScheduleSetID = other.ID; return in },
			field: "master_event_id",
			want:  "master is in another schedule set",
		},
		{
			name:  "recurrence on exception",
			in:    func() EventInput { in := exception(); in.RecurFreq = RECUR_WEEKLY; return in },
			field: "recur_freq",
			want:  "not allowed on a detached exception",
		},
		{
			name:  "exception without set",
			in:    func() EventInput { in := exception(); in.ScheduleSetID = ""; return in },
			field: "master_event_id",
			want:  "requires schedule_set_id",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Create(ctx, tc.in())
			if got := fieldsOf(t, err)[tc.field]; got != tc.want {
				t.Fatalf("%s = %q, want %q", tc.field, got, tc.want)
			}
		})
	}
}

func TestEventService_createException_persistsMaster(t *testing.T) {
	svc, _ := newTestEventService(t)
	ctx := context.Background()
	set := seedEventScheduleSet(t, svc, "Fall")
	master, err := svc.Create(ctx, recurringInput(t, set.ID))
	if err != nil {
		t.Fatalf("seed master: %v", err)
	}

	created, err := svc.Create(ctx, EventInput{
		Title:         "Calc 2 (moved)",
		StartsAt:      mustTime(t, "2026-09-11T14:00:00Z"),
		EndsAt:        mustTime(t, "2026-09-11T17:00:00Z"),
		ScheduleSetID: set.ID,
		MasterEventID: master.ID,
	})
	if err != nil {
		t.Fatalf("Create exception: %v", err)
	}
	if created.MasterEventID == nil || *created.MasterEventID != master.ID {
		t.Errorf("MasterEventID = %v, want %s", created.MasterEventID, master.ID)
	}
	if created.RecurFreq != nil || len(created.RecurDays) != 0 {
		t.Errorf("exception rule = %v/%v, want none", created.RecurFreq, created.RecurDays)
	}
}

func TestEventService_update_withTrashedSetLink_keepsWorking(t *testing.T) {
	svc, _ := newTestEventService(t)
	ctx := context.Background()
	set := seedEventScheduleSet(t, svc, "Fall")
	master, err := svc.Create(ctx, recurringInput(t, set.ID))
	if err != nil {
		t.Fatalf("seed master: %v", err)
	}
	if err := NewScheduleSetService(svc.q).Delete(ctx, set.ID); err != nil {
		t.Fatalf("trash set: %v", err)
	}

	updated, err := svc.Update(ctx, master.ID, EventPatch{Title: ptr("Calc 2 room B")})
	if err != nil {
		t.Fatalf("Update title: %v", err)
	}
	if updated.Title != "Calc 2 room B" {
		t.Errorf("Title = %q", updated.Title)
	}
	if derefString(updated.ScheduleSetID) != set.ID {
		t.Errorf("ScheduleSetID = %v, want the trashed set kept", updated.ScheduleSetID)
	}
	if updated.RecurFreq == nil || *updated.RecurFreq != RECUR_WEEKLY {
		t.Errorf("RecurFreq = %v, want weekly kept", updated.RecurFreq)
	}

	recurred, err := svc.Update(ctx, master.ID, EventPatch{
		RecurInterval:  ptr(3),
		RecurDays:      &[]int{1},
		RecurStartTime: ptr("15:00"),
		RecurEndTime:   ptr("18:00"),
	})
	if err != nil {
		t.Fatalf("Update rule: %v", err)
	}
	if recurred.RecurInterval != 3 || !slices.Equal(recurred.RecurDays, []int{1}) {
		t.Errorf("rule = %d/%v, want 3/[1]", recurred.RecurInterval, recurred.RecurDays)
	}
	if recurred.RecurStartTime == nil || *recurred.RecurStartTime != "15:00" ||
		recurred.RecurEndTime == nil || *recurred.RecurEndTime != "18:00" {
		t.Errorf("times = %v/%v, want 15:00/18:00", recurred.RecurStartTime, recurred.RecurEndTime)
	}
}

func TestEventService_update_clearSetWithRule_rejected(t *testing.T) {
	svc, _ := newTestEventService(t)
	ctx := context.Background()
	set := seedEventScheduleSet(t, svc, "Fall")
	master, err := svc.Create(ctx, recurringInput(t, set.ID))
	if err != nil {
		t.Fatalf("seed master: %v", err)
	}

	_, err = svc.Update(ctx, master.ID, EventPatch{ScheduleSetID: ptr("")})
	if got := fieldsOf(t, err)["schedule_set_id"]; got != "required for a recurring event" {
		t.Fatalf("schedule_set_id = %q, want the rule-requires-set message", got)
	}
}

func TestEventService_update_clearFreq_normalizesSingular(t *testing.T) {
	svc, _ := newTestEventService(t)
	ctx := context.Background()
	set := seedEventScheduleSet(t, svc, "Fall")
	master, err := svc.Create(ctx, recurringInput(t, set.ID))
	if err != nil {
		t.Fatalf("seed master: %v", err)
	}

	updated, err := svc.Update(ctx, master.ID, EventPatch{RecurFreq: ptr("")})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.RecurFreq != nil || len(updated.RecurDays) != 0 ||
		updated.RecurStartTime != nil || updated.RecurEndTime != nil {
		t.Errorf("rule = %v/%v/%v/%v, want all cleared",
			updated.RecurFreq, updated.RecurDays, updated.RecurStartTime, updated.RecurEndTime)
	}
	if updated.RecurInterval != RECUR_INTERVAL_MIN {
		t.Errorf("RecurInterval = %d, want %d", updated.RecurInterval, RECUR_INTERVAL_MIN)
	}
	if derefString(updated.ScheduleSetID) != set.ID {
		t.Errorf("ScheduleSetID = %v, want the set kept", updated.ScheduleSetID)
	}

	row, err := svc.q.GetEvent(ctx, master.ID)
	if err != nil {
		t.Fatalf("re-read: %v", err)
	}
	if row.RecurFreq != nil || row.RecurDays != nil || row.RecurStartTime != nil || row.RecurEndTime != nil {
		t.Errorf("stored rule = %v/%v/%v/%v, want NULLs",
			row.RecurFreq, row.RecurDays, row.RecurStartTime, row.RecurEndTime)
	}
}

func TestEventService_update_masterSelfReference_rejected(t *testing.T) {
	svc, _ := newTestEventService(t)
	ctx := context.Background()
	set := seedEventScheduleSet(t, svc, "Fall")
	master, err := svc.Create(ctx, recurringInput(t, set.ID))
	if err != nil {
		t.Fatalf("seed master: %v", err)
	}

	_, err = svc.Update(ctx, master.ID, EventPatch{MasterEventID: ptr(master.ID)})
	if got := fieldsOf(t, err)["master_event_id"]; got != "must not reference itself" {
		t.Fatalf("master_event_id = %q, want the self-reference message", got)
	}
}

func TestEventService_update_exceptionMasterChange_validates(t *testing.T) {
	svc, _ := newTestEventService(t)
	ctx := context.Background()
	set := seedEventScheduleSet(t, svc, "Fall")
	first, err := svc.Create(ctx, recurringInput(t, set.ID))
	if err != nil {
		t.Fatalf("seed first master: %v", err)
	}
	secondInput := recurringInput(t, set.ID)
	secondInput.Title = "Physics"
	second, err := svc.Create(ctx, secondInput)
	if err != nil {
		t.Fatalf("seed second master: %v", err)
	}
	exception, err := svc.Create(ctx, EventInput{
		Title:         "Calc 2 (moved)",
		StartsAt:      mustTime(t, "2026-09-11T14:00:00Z"),
		EndsAt:        mustTime(t, "2026-09-11T17:00:00Z"),
		ScheduleSetID: set.ID,
		MasterEventID: first.ID,
	})
	if err != nil {
		t.Fatalf("seed exception: %v", err)
	}

	_, err = svc.Update(ctx, exception.ID, EventPatch{MasterEventID: ptr("ev_missing")})
	if got := fieldsOf(t, err)["master_event_id"]; got != "unknown event" {
		t.Fatalf("unknown master = %q, want \"unknown event\"", got)
	}

	updated, err := svc.Update(ctx, exception.ID, EventPatch{MasterEventID: ptr(second.ID)})
	if err != nil {
		t.Fatalf("Update to the second master: %v", err)
	}
	if updated.MasterEventID == nil || *updated.MasterEventID != second.ID {
		t.Errorf("MasterEventID = %v, want %s", updated.MasterEventID, second.ID)
	}
}

func TestEventService_createScheduleSetLookup_dbError(t *testing.T) {
	svc, db := newTestEventService(t)
	set := seedEventScheduleSet(t, svc, "Fall")
	mustExec(t, db, `DROP TABLE schedule_sets`)

	if _, err := svc.Create(context.Background(), recurringInput(t, set.ID)); err == nil {
		t.Fatal("Create = nil, want the schedule-set lookup error")
	}
}

func TestEventService_createMasterLookup_dbError(t *testing.T) {
	svc, db := newTestEventService(t)
	set := seedEventScheduleSet(t, svc, "Fall")
	mustExec(t, db, `DROP TABLE events`)

	_, err := svc.Create(context.Background(), EventInput{
		Title:         "Calc 2 (moved)",
		StartsAt:      mustTime(t, "2026-09-11T14:00:00Z"),
		EndsAt:        mustTime(t, "2026-09-11T17:00:00Z"),
		ScheduleSetID: set.ID,
		MasterEventID: "ev_x",
	})
	if err == nil {
		t.Fatal("Create = nil, want the master lookup error")
	}
}

func TestParseRecurDays_malformed_returnsNil(t *testing.T) {
	t.Parallel()

	for _, stored := range []*string{nil, ptr(""), ptr("1,x"), ptr("1,,5")} {
		if got := parseRecurDays(stored); got != nil {
			t.Errorf("parseRecurDays(%v) = %v, want nil", stored, got)
		}
	}
	if got := parseRecurDays(ptr("3, 1,3")); !slices.Equal(got, []int{3, 1, 3}) {
		t.Errorf("parseRecurDays = %v, want [3 1 3]", got)
	}
}
