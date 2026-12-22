package service

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noted/internal/database"
	"noted/internal/database/generated"
)

func newTestScheduleSetService(t *testing.T) (*ScheduleSetService, *sql.DB) {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "schedule_sets.db"))
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewScheduleSetService(generated.New(db)), db
}

func seedScheduleSet(t *testing.T, svc *ScheduleSetService, name string) ScheduleSet {
	t.Helper()
	set, err := svc.Create(context.Background(), ScheduleSetInput{
		Name:       name,
		StartsOn:   "2026-09-01",
		EndsOn:     "2026-12-20",
		ColorToken: 2,
	})
	if err != nil {
		t.Fatalf("seed schedule set %q: %v", name, err)
	}
	return set
}

// seedSetEvent writes a member event straight through the queries (the
// event service grows schedule_set_id in the next phase).
func seedSetEvent(t *testing.T, svc *ScheduleSetService, db *sql.DB, setID string) {
	t.Helper()
	now := formatStored(time.Now())
	row, err := svc.q.CreateEvent(context.Background(), generated.CreateEventParams{
		ID:        "ev_member",
		Title:     "Calc 2",
		StartsAt:  "2026-09-04T07:00:00Z",
		EndsAt:    "2026-09-04T10:00:00Z",
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("seed event: %v", err)
	}
	if _, err := db.Exec(`UPDATE events SET schedule_set_id = ? WHERE id = ?`, setID, row.ID); err != nil {
		t.Fatalf("link event: %v", err)
	}
}

func TestScheduleSetService_create_persistsSanitizedInput(t *testing.T) {
	svc, _ := newTestScheduleSetService(t)

	created, err := svc.Create(context.Background(), ScheduleSetInput{
		Name:       "  Fall 2026  ",
		StartsOn:   "2026-09-01",
		EndsOn:     "2026-12-20",
		ColorToken: 3,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID == "" || created.CreatedAt == "" || created.UpdatedAt == "" {
		t.Fatalf("id/timestamps empty: %+v", created)
	}
	if created.Name != "Fall 2026" {
		t.Errorf("Name = %q, want trimmed", created.Name)
	}
	if created.ColorToken != 3 {
		t.Errorf("ColorToken = %d, want 3", created.ColorToken)
	}
}

func TestScheduleSetService_create_validation(t *testing.T) {
	svc, _ := newTestScheduleSetService(t)

	cases := []struct {
		name  string
		in    ScheduleSetInput
		field string
		want  string
	}{
		{
			name:  "empty name",
			in:    ScheduleSetInput{Name: "  ", StartsOn: "2026-09-01", EndsOn: "2026-09-30"},
			field: "name",
			want:  "required",
		},
		{
			name:  "too long name",
			in:    ScheduleSetInput{Name: strings.Repeat("s", 201), StartsOn: "2026-09-01", EndsOn: "2026-09-30"},
			field: "name",
			want:  "must be at most 200 characters",
		},
		{
			name:  "bad starts_on",
			in:    ScheduleSetInput{Name: "Fall", StartsOn: "09/01/2026", EndsOn: "2026-09-30"},
			field: "starts_on",
			want:  "required YYYY-MM-DD",
		},
		{
			name:  "bad ends_on",
			in:    ScheduleSetInput{Name: "Fall", StartsOn: "2026-09-01", EndsOn: "09/30/2026"},
			field: "ends_on",
			want:  "required YYYY-MM-DD",
		},
		{
			name:  "ends before starts",
			in:    ScheduleSetInput{Name: "Fall", StartsOn: "2026-09-30", EndsOn: "2026-09-01"},
			field: "ends_on",
			want:  "must be on or after starts_on",
		},
		{
			name:  "negative color",
			in:    ScheduleSetInput{Name: "Fall", StartsOn: "2026-09-01", EndsOn: "2026-09-30", ColorToken: -1},
			field: "color_token",
			want:  "must be between 0 and 5",
		},
		{
			name:  "color above palette",
			in:    ScheduleSetInput{Name: "Fall", StartsOn: "2026-09-01", EndsOn: "2026-09-30", ColorToken: 6},
			field: "color_token",
			want:  "must be between 0 and 5",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Create(context.Background(), tc.in)
			if got := fieldsOf(t, err)[tc.field]; got != tc.want {
				t.Fatalf("%s field = %q, want %q", tc.field, got, tc.want)
			}
		})
	}
}

func TestScheduleSetService_list_ordersAndExcludesDeleted(t *testing.T) {
	svc, _ := newTestScheduleSetService(t)
	spring := seedScheduleSet(t, svc, "Spring")
	fall := seedScheduleSet(t, svc, "Fall")
	if _, err := svc.Update(context.Background(), spring.ID, ScheduleSetPatch{
		StartsOn: ptr("2026-02-01"),
		EndsOn:   ptr("2026-06-30"),
	}); err != nil {
		t.Fatalf("Update spring: %v", err)
	}

	sets, err := svc.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sets) != 2 || sets[0].ID != spring.ID || sets[1].ID != fall.ID {
		t.Fatalf("sets = %+v, want spring then fall", sets)
	}

	if err := svc.Delete(context.Background(), spring.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	sets, err = svc.List(context.Background())
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	if len(sets) != 1 || sets[0].ID != fall.ID {
		t.Fatalf("sets after delete = %+v, want only fall", sets)
	}
}

func TestScheduleSetService_get_missing_404(t *testing.T) {
	svc, _ := newTestScheduleSetService(t)

	_, err := svc.Get(context.Background(), "set_missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get = %v, want ErrNotFound", err)
	}
}

func TestScheduleSetService_update_partialMerge(t *testing.T) {
	svc, _ := newTestScheduleSetService(t)
	set := seedScheduleSet(t, svc, "Fall")

	renamed, err := svc.Update(context.Background(), set.ID, ScheduleSetPatch{Name: ptr("Fall 2026")})
	if err != nil {
		t.Fatalf("Update name: %v", err)
	}
	if renamed.Name != "Fall 2026" || renamed.StartsOn != set.StartsOn || renamed.EndsOn != set.EndsOn || renamed.ColorToken != set.ColorToken {
		t.Fatalf("renamed = %+v, want only the name changed", renamed)
	}

	recolored, err := svc.Update(context.Background(), set.ID, ScheduleSetPatch{ColorToken: ptr(int64(5))})
	if err != nil {
		t.Fatalf("Update color: %v", err)
	}
	if recolored.ColorToken != 5 || recolored.Name != "Fall 2026" {
		t.Fatalf("recolored = %+v, want only the color changed", recolored)
	}

	moved, err := svc.Update(context.Background(), set.ID, ScheduleSetPatch{
		StartsOn: ptr("2026-10-01"),
		EndsOn:   ptr("2027-01-15"),
	})
	if err != nil {
		t.Fatalf("Update dates: %v", err)
	}
	if moved.StartsOn != "2026-10-01" || moved.EndsOn != "2027-01-15" {
		t.Fatalf("moved = %+v, want the new interval", moved)
	}
}

func TestScheduleSetService_update_validation(t *testing.T) {
	svc, _ := newTestScheduleSetService(t)
	set := seedScheduleSet(t, svc, "Fall")

	if _, err := svc.Update(context.Background(), set.ID, ScheduleSetPatch{ColorToken: ptr(int64(9))}); fieldsOf(t, err)["color_token"] == "" {
		t.Fatal("Update with color 9 = no color_token field, want validation error")
	}

	if _, err := svc.Update(context.Background(), set.ID, ScheduleSetPatch{EndsOn: ptr("2026-08-01")}); fieldsOf(t, err)["ends_on"] == "" {
		t.Fatal("Update with ends before starts = no ends_on field, want validation error")
	}

	if _, err := svc.Update(context.Background(), "set_missing", ScheduleSetPatch{Name: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update missing = %v, want ErrNotFound", err)
	}
}

func TestScheduleSetService_deleteThenRestore(t *testing.T) {
	svc, _ := newTestScheduleSetService(t)
	set := seedScheduleSet(t, svc, "Fall")

	if err := svc.Delete(context.Background(), set.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := svc.Get(context.Background(), set.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after delete = %v, want ErrNotFound", err)
	}
	if err := svc.Delete(context.Background(), set.ID); err != nil {
		t.Fatalf("second Delete = %v, want idempotent no-op", err)
	}
	if err := svc.Delete(context.Background(), "set_missing"); err != nil {
		t.Fatalf("Delete missing = %v, want idempotent no-op", err)
	}

	restored, err := svc.Restore(context.Background(), set.ID)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if restored.ID != set.ID {
		t.Fatalf("Restore = %+v, want %s", restored, set.ID)
	}
	if _, err := svc.Get(context.Background(), set.ID); err != nil {
		t.Fatalf("Get after restore: %v", err)
	}
}

func TestScheduleSetService_restore_missing_404(t *testing.T) {
	svc, _ := newTestScheduleSetService(t)

	_, err := svc.Restore(context.Background(), "set_missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Restore = %v, want ErrNotFound", err)
	}
}

func TestScheduleSetService_purge_removesOnlyExpired(t *testing.T) {
	svc, db := newTestScheduleSetService(t)
	old := seedScheduleSet(t, svc, "Old")
	fresh := seedScheduleSet(t, svc, "Fresh")

	if err := svc.Delete(context.Background(), old.ID); err != nil {
		t.Fatalf("Delete old: %v", err)
	}
	if err := svc.Delete(context.Background(), fresh.ID); err != nil {
		t.Fatalf("Delete fresh: %v", err)
	}
	expired := formatStored(time.Now().Add(-SOFT_DELETE_RETENTION - time.Hour))
	if _, err := db.Exec(`UPDATE schedule_sets SET deleted_at = ? WHERE id = ?`, expired, old.ID); err != nil {
		t.Fatalf("age old set: %v", err)
	}

	removed, err := svc.Purge(context.Background(), time.Now())
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1 (only the expired row)", removed)
	}
	if _, err := svc.Restore(context.Background(), old.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Restore purged = %v, want ErrNotFound", err)
	}
	if _, err := svc.Restore(context.Background(), fresh.ID); err != nil {
		t.Fatalf("Restore fresh: %v", err)
	}
}

func TestScheduleSetService_detail_returnsSetAndLiveMembers(t *testing.T) {
	svc, db := newTestScheduleSetService(t)
	set := seedScheduleSet(t, svc, "Fall")
	seedSetEvent(t, svc, db, set.ID)

	detail, err := svc.Detail(context.Background(), set.ID)
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Set.ID != set.ID {
		t.Fatalf("Set = %+v, want %s", detail.Set, set.ID)
	}
	if len(detail.Events) != 1 || detail.Events[0].Title != "Calc 2" {
		t.Fatalf("Events = %+v, want the seeded member", detail.Events)
	}
}

func TestScheduleSetService_detail_missing_404(t *testing.T) {
	svc, _ := newTestScheduleSetService(t)

	if _, err := svc.Detail(context.Background(), "set_missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Detail = %v, want ErrNotFound", err)
	}
}

func TestScheduleSetService_get_dbError(t *testing.T) {
	svc, db := newTestScheduleSetService(t)
	mustExec(t, db, `DROP TABLE schedule_sets`)

	if _, err := svc.Get(context.Background(), "set_x"); err == nil {
		t.Fatal("Get = nil, want error after dropping schedule_sets")
	}
}

func TestScheduleSetService_list_dbError(t *testing.T) {
	svc, db := newTestScheduleSetService(t)
	mustExec(t, db, `DROP TABLE schedule_sets`)

	if _, err := svc.List(context.Background()); err == nil {
		t.Fatal("List = nil, want error after dropping schedule_sets")
	}
}

func TestScheduleSetService_create_dbError(t *testing.T) {
	svc, db := newTestScheduleSetService(t)
	mustExec(t, db, `DROP TABLE schedule_sets`)

	if _, err := svc.Create(context.Background(), ScheduleSetInput{
		Name: "Fall", StartsOn: "2026-09-01", EndsOn: "2026-09-30",
	}); err == nil {
		t.Fatal("Create = nil, want error after dropping schedule_sets")
	}
}

func TestScheduleSetService_updateWrite_dbError(t *testing.T) {
	svc, db := newTestScheduleSetService(t)
	set := seedScheduleSet(t, svc, "Fall")
	mustExec(t, db, `CREATE TRIGGER trg_sets_block_update BEFORE UPDATE ON schedule_sets
		BEGIN SELECT RAISE(ABORT, 'blocked'); END`)

	if _, err := svc.Update(context.Background(), set.ID, ScheduleSetPatch{Name: ptr("x")}); err == nil {
		t.Fatal("Update = nil, want error from blocked write")
	}
}

func TestScheduleSetService_detailEvents_dbError(t *testing.T) {
	svc, db := newTestScheduleSetService(t)
	set := seedScheduleSet(t, svc, "Fall")
	mustExec(t, db, `DROP TABLE events`)

	if _, err := svc.Detail(context.Background(), set.ID); err == nil {
		t.Fatal("Detail = nil, want error after dropping events")
	}
}

func TestScheduleSetService_delete_dbError(t *testing.T) {
	svc, db := newTestScheduleSetService(t)
	set := seedScheduleSet(t, svc, "Fall")
	mustExec(t, db, `CREATE TRIGGER trg_sets_block_update BEFORE UPDATE ON schedule_sets
		BEGIN SELECT RAISE(ABORT, 'blocked'); END`)

	if err := svc.Delete(context.Background(), set.ID); err == nil {
		t.Fatal("Delete = nil, want error from blocked write")
	}
}

func TestScheduleSetService_deletePurgeFailure_isLoggedNotReturned(t *testing.T) {
	svc, db := newTestScheduleSetService(t)
	expired := seedScheduleSet(t, svc, "Expired")
	if err := svc.Delete(context.Background(), expired.ID); err != nil {
		t.Fatalf("Delete expired: %v", err)
	}
	old := formatStored(time.Now().Add(-SOFT_DELETE_RETENTION - time.Hour))
	if _, err := db.Exec(`UPDATE schedule_sets SET deleted_at = ? WHERE id = ?`, old, expired.ID); err != nil {
		t.Fatalf("age expired set: %v", err)
	}
	mustExec(t, db, `CREATE TRIGGER trg_sets_block_delete BEFORE DELETE ON schedule_sets
		BEGIN SELECT RAISE(ABORT, 'blocked'); END`)

	fresh := seedScheduleSet(t, svc, "Fresh")
	if err := svc.Delete(context.Background(), fresh.ID); err != nil {
		t.Fatalf("Delete = %v, want purge failure tolerated", err)
	}
}

func TestScheduleSetService_restore_dbError(t *testing.T) {
	svc, db := newTestScheduleSetService(t)
	set := seedScheduleSet(t, svc, "Fall")
	if err := svc.Delete(context.Background(), set.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	mustExec(t, db, `CREATE TRIGGER trg_sets_block_update BEFORE UPDATE ON schedule_sets
		BEGIN SELECT RAISE(ABORT, 'blocked'); END`)

	if _, err := svc.Restore(context.Background(), set.ID); err == nil {
		t.Fatal("Restore = nil, want error from blocked write")
	}
}

func TestScheduleSetService_purge_dbError(t *testing.T) {
	svc, db := newTestScheduleSetService(t)
	mustExec(t, db, `DROP TABLE schedule_sets`)

	if _, err := svc.Purge(context.Background(), time.Now()); err == nil {
		t.Fatal("Purge = nil, want error after dropping schedule_sets")
	}
}
