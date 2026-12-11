package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"noted/internal/database"
	"noted/internal/database/generated"
	"noted/internal/service"

	"github.com/go-chi/chi/v5"
)

// newTestScheduleSetsHandler mirrors router.go's schedule-set route table.
func newTestScheduleSetsHandler(t *testing.T) (http.Handler, *sql.DB) {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "handler-schedule-sets.db"))
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	svc := service.NewScheduleSetService(generated.New(db))
	h := New(nil, nil, nil, nil, nil, nil, svc, nil, false)

	r := chi.NewRouter()
	r.Get("/api/schedule-sets", h.ListScheduleSets)
	r.Post("/api/schedule-sets", h.CreateScheduleSet)
	r.Get("/api/schedule-sets/{id}", h.GetScheduleSet)
	r.Patch("/api/schedule-sets/{id}", h.UpdateScheduleSet)
	r.Delete("/api/schedule-sets/{id}", h.DeleteScheduleSet)
	r.Post("/api/schedule-sets/{id}/restore", h.RestoreScheduleSet)
	return r, db
}

func decodeScheduleSet(t *testing.T, rec *httptest.ResponseRecorder) scheduleSetJSON {
	t.Helper()
	var set scheduleSetJSON
	if err := json.NewDecoder(rec.Body).Decode(&set); err != nil {
		t.Fatalf("decode schedule set: %v", err)
	}
	return set
}

func createScheduleSetViaAPI(t *testing.T, router http.Handler, body string) scheduleSetJSON {
	t.Helper()
	rec := httpRequest(t, router, http.MethodPost, "/api/schedule-sets", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed schedule set status = %d, body %s", rec.Code, rec.Body.String())
	}
	return decodeScheduleSet(t, rec)
}

func TestListScheduleSets_ok_returnsCreatedSets(t *testing.T) {
	router, _ := newTestScheduleSetsHandler(t)
	created := createScheduleSetViaAPI(t, router, `{"name":"Fall","starts_on":"2026-09-01","ends_on":"2026-12-20"}`)

	rec := httpRequest(t, router, http.MethodGet, "/api/schedule-sets", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	var body scheduleSetsListResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].ID != created.ID || body.Data[0].Name != "Fall" {
		t.Fatalf("data = %+v, want the created set", body.Data)
	}
}

func TestListScheduleSets_dbError_500(t *testing.T) {
	router, db := newTestScheduleSetsHandler(t)
	if _, err := db.Exec(`DROP TABLE schedule_sets`); err != nil {
		t.Fatalf("drop: %v", err)
	}

	rec := httpRequest(t, router, http.MethodGet, "/api/schedule-sets", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestCreateScheduleSet_ok_defaultsColorZero(t *testing.T) {
	router, _ := newTestScheduleSetsHandler(t)

	set := createScheduleSetViaAPI(t, router, `{"name":"Fall 2026","starts_on":"2026-09-01","ends_on":"2026-12-20"}`)
	if set.ID == "" || set.Name != "Fall 2026" || set.StartsOn != "2026-09-01" || set.EndsOn != "2026-12-20" {
		t.Fatalf("set = %+v", set)
	}
	if set.ColorToken != 0 {
		t.Errorf("ColorToken = %d, want default 0", set.ColorToken)
	}
	if set.CreatedAt == "" || set.UpdatedAt == "" {
		t.Errorf("timestamps empty: %+v", set)
	}
}

func TestCreateScheduleSet_ok_explicitColor(t *testing.T) {
	router, _ := newTestScheduleSetsHandler(t)

	set := createScheduleSetViaAPI(t, router, `{"name":"Work","starts_on":"2026-01-01","ends_on":"2026-12-31","color_token":4}`)
	if set.ColorToken != 4 {
		t.Fatalf("ColorToken = %d, want 4", set.ColorToken)
	}
}

func TestCreateScheduleSet_badRequests(t *testing.T) {
	router, _ := newTestScheduleSetsHandler(t)

	empty := httpRequest(t, router, http.MethodPost, "/api/schedule-sets", `{"name":"  ","starts_on":"2026-09-01","ends_on":"2026-12-20"}`)
	if empty.Code != http.StatusBadRequest || !fieldIs(t, empty, "name", "required") {
		t.Fatalf("empty name: code %d body %s", empty.Code, empty.Body.String())
	}

	unknown := httpRequest(t, router, http.MethodPost, "/api/schedule-sets", `{"name":"Fall","starts_on":"2026-09-01","ends_on":"2026-12-20","recur":"weekly"}`)
	if unknown.Code != http.StatusBadRequest {
		t.Fatalf("unknown key: code %d, want 400", unknown.Code)
	}

	malformed := httpRequest(t, router, http.MethodPost, "/api/schedule-sets", `{`)
	if malformed.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON: code %d, want 400", malformed.Code)
	}
}

func TestGetScheduleSet_ok_includesMembers(t *testing.T) {
	router, db := newTestScheduleSetsHandler(t)
	set := createScheduleSetViaAPI(t, router, `{"name":"Fall","starts_on":"2026-09-01","ends_on":"2026-12-20"}`)
	if _, err := db.Exec(
		`INSERT INTO events (id, title, starts_at, ends_at, created_at, updated_at, schedule_set_id)
		 VALUES ('ev_member', 'Calc 2', '2026-09-04T07:00:00Z', '2026-09-04T10:00:00Z',
		         '2026-09-01T00:00:00Z', '2026-09-01T00:00:00Z', ?)`, set.ID,
	); err != nil {
		t.Fatalf("seed member: %v", err)
	}

	rec := httpRequest(t, router, http.MethodGet, "/api/schedule-sets/"+set.ID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	var body scheduleSetDetailJSON
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.ID != set.ID || body.Name != "Fall" {
		t.Fatalf("set = %+v, want the created set at the top level", body)
	}
	if len(body.Events) != 1 || body.Events[0].Title != "Calc 2" {
		t.Fatalf("events = %+v, want the seeded member", body.Events)
	}
}

func TestGetScheduleSet_missing_404(t *testing.T) {
	router, _ := newTestScheduleSetsHandler(t)

	rec := httpRequest(t, router, http.MethodGet, "/api/schedule-sets/set_missing", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestUpdateScheduleSet_ok_partial(t *testing.T) {
	router, _ := newTestScheduleSetsHandler(t)
	set := createScheduleSetViaAPI(t, router, `{"name":"Fall","starts_on":"2026-09-01","ends_on":"2026-12-20"}`)

	rec := httpRequest(t, router, http.MethodPatch, "/api/schedule-sets/"+set.ID,
		`{"name":"Fall 2026","starts_on":"2026-09-05","ends_on":"2026-12-18","color_token":5}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body.String())
	}
	updated := decodeScheduleSet(t, rec)
	if updated.Name != "Fall 2026" || updated.StartsOn != "2026-09-05" || updated.EndsOn != "2026-12-18" || updated.ColorToken != 5 {
		t.Fatalf("updated = %+v", updated)
	}
}

func TestUpdateScheduleSet_badRequests(t *testing.T) {
	router, _ := newTestScheduleSetsHandler(t)
	set := createScheduleSetViaAPI(t, router, `{"name":"Fall","starts_on":"2026-09-01","ends_on":"2026-12-20"}`)

	empty := httpRequest(t, router, http.MethodPatch, "/api/schedule-sets/"+set.ID, `{}`)
	if empty.Code != http.StatusBadRequest || !fieldIs(t, empty, "body", "at least one field required") {
		t.Fatalf("empty patch: code %d body %s", empty.Code, empty.Body.String())
	}

	invalid := httpRequest(t, router, http.MethodPatch, "/api/schedule-sets/"+set.ID, `{"color_token":9}`)
	if invalid.Code != http.StatusBadRequest || !fieldIs(t, invalid, "color_token", "must be between 0 and 5") {
		t.Fatalf("invalid color: code %d body %s", invalid.Code, invalid.Body.String())
	}

	missing := httpRequest(t, router, http.MethodPatch, "/api/schedule-sets/set_missing", `{"name":"x"}`)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing: code %d, want 404", missing.Code)
	}

	malformed := httpRequest(t, router, http.MethodPatch, "/api/schedule-sets/"+set.ID, `{`)
	if malformed.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON: code %d, want 400", malformed.Code)
	}
}

func TestDeleteScheduleSet_okThenRestore(t *testing.T) {
	router, _ := newTestScheduleSetsHandler(t)
	set := createScheduleSetViaAPI(t, router, `{"name":"Fall","starts_on":"2026-09-01","ends_on":"2026-12-20"}`)

	deleted := httpRequest(t, router, http.MethodDelete, "/api/schedule-sets/"+set.ID, "")
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204", deleted.Code)
	}
	if got := httpRequest(t, router, http.MethodGet, "/api/schedule-sets/"+set.ID, ""); got.Code != http.StatusNotFound {
		t.Fatalf("get after delete = %d, want 404", got.Code)
	}

	restored := httpRequest(t, router, http.MethodPost, "/api/schedule-sets/"+set.ID+"/restore", "")
	if restored.Code != http.StatusOK {
		t.Fatalf("restore status = %d, body %s", restored.Code, restored.Body.String())
	}
	if decodeScheduleSet(t, restored).ID != set.ID {
		t.Fatalf("restore body = %s, want the set", restored.Body.String())
	}
}

func TestDeleteScheduleSet_dbError_500(t *testing.T) {
	router, db := newTestScheduleSetsHandler(t)
	set := createScheduleSetViaAPI(t, router, `{"name":"Fall","starts_on":"2026-09-01","ends_on":"2026-12-20"}`)
	if _, err := db.Exec(`CREATE TRIGGER trg_sets_block_update BEFORE UPDATE ON schedule_sets
		BEGIN SELECT RAISE(ABORT, 'blocked'); END`); err != nil {
		t.Fatalf("trigger: %v", err)
	}

	rec := httpRequest(t, router, http.MethodDelete, "/api/schedule-sets/"+set.ID, "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
}

func TestRestoreScheduleSet_missing_404(t *testing.T) {
	router, _ := newTestScheduleSetsHandler(t)

	rec := httpRequest(t, router, http.MethodPost, "/api/schedule-sets/set_missing/restore", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}
