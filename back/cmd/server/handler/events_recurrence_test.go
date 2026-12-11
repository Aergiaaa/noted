package handler

import (
	"database/sql"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// seedScheduleSetRow writes the container directly: these tests pin the
// event wire shape, not the schedule-set endpoints (their own test file).
func seedScheduleSetRow(t *testing.T, db *sql.DB, id string) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO schedule_sets (id, name, starts_on, ends_on, color_token, created_at, updated_at)
		 VALUES (?, 'Fall', '2026-09-01', '2026-12-20', 0, '2026-09-01T00:00:00Z', '2026-09-01T00:00:00Z')`,
		id,
	); err != nil {
		t.Fatalf("seed schedule set: %v", err)
	}
}

func createRecurringViaAPI(t *testing.T, router http.Handler) eventJSON {
	t.Helper()
	rec := httpRequest(t, router, http.MethodPost, "/api/events",
		`{"title":"Calc 2","starts_at":"2026-09-04T14:00:00Z","ends_at":"2026-09-04T17:00:00Z",
		  "schedule_set_id":"set_fall","recur_freq":"weekly","recur_interval":2,
		  "recur_days":[5,1],"recur_start_time":"14:00","recur_end_time":"17:00"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create recurring status = %d, body %s", rec.Code, rec.Body.String())
	}

	return decodeEvent(t, rec)
}

func TestCreateEvent_recurring_returnsRuleShape(t *testing.T) {
	_, router, _, db := newTestEventsHandler(t)
	seedScheduleSetRow(t, db, "set_fall")

	event := createRecurringViaAPI(t, router)
	if event.ScheduleSetID == nil || *event.ScheduleSetID != "set_fall" {
		t.Errorf("ScheduleSetID = %v, want set_fall", event.ScheduleSetID)
	}
	if event.RecurFreq == nil || *event.RecurFreq != "weekly" || event.RecurInterval != 2 {
		t.Errorf("rule = %v/%d, want weekly/2", event.RecurFreq, event.RecurInterval)
	}
	if !slices.Equal(event.RecurDays, []int{1, 5}) {
		t.Errorf("RecurDays = %v, want [1 5]", event.RecurDays)
	}
	if event.RecurStartTime == nil || *event.RecurStartTime != "14:00" ||
		event.RecurEndTime == nil || *event.RecurEndTime != "17:00" {
		t.Errorf("times = %v/%v", event.RecurStartTime, event.RecurEndTime)
	}
	if event.MasterEventID != nil || event.OccurrenceDate != nil {
		t.Errorf("MasterEventID/OccurrenceDate = %v/%v, want nil/nil", event.MasterEventID, event.OccurrenceDate)
	}
}

func TestCreateEvent_singular_emitsEmptyRecurDays(t *testing.T) {
	_, router, _, _ := newTestEventsHandler(t)

	rec := httpRequest(t, router, http.MethodPost, "/api/events",
		`{"title":"Dentist","starts_at":"2026-10-14T09:00:00Z","ends_at":"2026-10-14T10:00:00Z"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	event := decodeEvent(t, rec)
	if event.RecurDays == nil || len(event.RecurDays) != 0 {
		t.Errorf("RecurDays = %v, want an empty non-nil array", event.RecurDays)
	}
	if event.RecurFreq != nil || event.RecurInterval != 1 {
		t.Errorf("rule = %v/%d, want nil/1", event.RecurFreq, event.RecurInterval)
	}
	if !strings.Contains(raw, `"recur_days":[]`) {
		t.Errorf("body = %s, want recur_days rendered as []", raw)
	}
}

func TestCreateEvent_recurrenceWithoutSet_400(t *testing.T) {
	_, router, _, _ := newTestEventsHandler(t)

	rec := httpRequest(t, router, http.MethodPost, "/api/events",
		`{"title":"Calc 2","starts_at":"2026-09-04T14:00:00Z","ends_at":"2026-09-04T17:00:00Z",
		  "recur_freq":"weekly","recur_days":[1],"recur_start_time":"14:00","recur_end_time":"17:00"}`)
	status, code, fields := decodeErr(t, rec)
	if status != http.StatusBadRequest || code != "validation_error" {
		t.Fatalf("status=%d code=%q", status, code)
	}
	if fields["schedule_set_id"] != "required for a recurring event" {
		t.Fatalf("fields = %v", fields)
	}
}

func TestCreateEvent_unknownRecurrenceKey_400(t *testing.T) {
	_, router, _, db := newTestEventsHandler(t)
	seedScheduleSetRow(t, db, "set_fall")

	rec := httpRequest(t, router, http.MethodPost, "/api/events",
		`{"title":"Calc 2","starts_at":"2026-09-04T14:00:00Z","ends_at":"2026-09-04T17:00:00Z",
		  "schedule_set_id":"set_fall","recur_weekday":1}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for the unknown key", rec.Code)
	}
}

func TestUpdateEvent_clearRecurrence_returnsSingular(t *testing.T) {
	_, router, _, db := newTestEventsHandler(t)
	seedScheduleSetRow(t, db, "set_fall")
	event := createRecurringViaAPI(t, router)

	rec := httpRequest(t, router, http.MethodPatch, "/api/events/"+event.ID, `{"recur_freq":""}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	updated := decodeEvent(t, rec)
	if updated.RecurFreq != nil || len(updated.RecurDays) != 0 || updated.RecurInterval != 1 {
		t.Errorf("rule = %v/%v/%d, want nil/[]/1", updated.RecurFreq, updated.RecurDays, updated.RecurInterval)
	}
	if updated.RecurStartTime != nil || updated.RecurEndTime != nil {
		t.Errorf("times = %v/%v, want nil/nil", updated.RecurStartTime, updated.RecurEndTime)
	}
	if updated.ScheduleSetID == nil || *updated.ScheduleSetID != "set_fall" {
		t.Errorf("ScheduleSetID = %v, want the set kept", updated.ScheduleSetID)
	}
}

func TestCreateEvent_exception_returnsMasterID(t *testing.T) {
	_, router, _, db := newTestEventsHandler(t)
	seedScheduleSetRow(t, db, "set_fall")
	master := createRecurringViaAPI(t, router)

	rec := httpRequest(t, router, http.MethodPost, "/api/events",
		`{"title":"Calc 2 (moved)","starts_at":"2026-09-11T14:00:00Z","ends_at":"2026-09-11T17:00:00Z",
		  "schedule_set_id":"set_fall","master_event_id":"`+master.ID+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	exception := decodeEvent(t, rec)
	if exception.MasterEventID == nil || *exception.MasterEventID != master.ID {
		t.Errorf("MasterEventID = %v, want %s", exception.MasterEventID, master.ID)
	}

	bad := httpRequest(t, router, http.MethodPatch, "/api/events/"+exception.ID, `{"recur_freq":"weekly"}`)
	status, _, fields := decodeErr(t, bad)
	if status != http.StatusBadRequest || fields["recur_freq"] != "not allowed on a detached exception" {
		t.Fatalf("status=%d fields=%v", status, fields)
	}
}
