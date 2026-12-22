package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"noted/internal/database/generated"
)

// SCHEDULE_SET_NAME_MAX_CHAR / SCHEDULE_SET_COLOR_MAX: API.md bounds.
const (
	SCHEDULE_SET_NAME_MAX_CHAR = 200
	SCHEDULE_SET_COLOR_MAX     = 5
)

// ScheduleSet is a dated container for recurring events (semester, work
// schedule). Members keep schedule_set_id until purge; the set itself
// leaves the grid through the same soft-delete path as every domain row.
type ScheduleSet struct {
	ID         string
	Name       string
	StartsOn   string
	EndsOn     string
	ColorToken int64
	CreatedAt  string
	UpdatedAt  string
}

// ScheduleSetInput is a fully-resolved create payload or a merged PATCH.
type ScheduleSetInput struct {
	Name       string
	StartsOn   string
	EndsOn     string
	ColorToken int64
}

// ScheduleSetPatch: a nil field keeps the stored value (API.md PATCH).
type ScheduleSetPatch struct {
	Name       *string
	StartsOn   *string
	EndsOn     *string
	ColorToken *int64
}

// ScheduleSetDetail is the GET /api/schedule-sets/:id view: the set plus
// every live member event (masters, singular rows, detached exceptions).
type ScheduleSetDetail struct {
	Set    ScheduleSet
	Events []Event
}

type ScheduleSetService struct {
	q *generated.Queries
}

func NewScheduleSetService(q *generated.Queries) *ScheduleSetService {
	return &ScheduleSetService{q: q}
}

// Get: a missing or soft-deleted id is ErrNotFound (the handler maps it
// to 404). Event validation uses this same live-only read.
func (s *ScheduleSetService) Get(ctx context.Context, id string) (ScheduleSet, error) {
	row, err := s.q.GetScheduleSet(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ScheduleSet{}, ErrNotFound
	}
	if err != nil {
		return ScheduleSet{}, err
	}

	return fromScheduleSetRow(row), nil
}

func (s *ScheduleSetService) List(ctx context.Context) ([]ScheduleSet, error) {
	rows, err := s.q.ListScheduleSets(ctx)
	if err != nil {
		return nil, err
	}

	sets := make([]ScheduleSet, len(rows))
	for i, row := range rows {
		sets[i] = fromScheduleSetRow(row)
	}

	return sets, nil
}

func (s *ScheduleSetService) Create(ctx context.Context, in ScheduleSetInput) (ScheduleSet, error) {
	in.Name = sanitizeLine(in.Name)
	if err := validateScheduleSet(in); err != nil {
		return ScheduleSet{}, err
	}

	now := formatStored(time.Now())
	row, err := s.q.CreateScheduleSet(ctx, generated.CreateScheduleSetParams{
		ID:         uuid.NewString(),
		Name:       in.Name,
		StartsOn:   in.StartsOn,
		EndsOn:     in.EndsOn,
		ColorToken: in.ColorToken,
		CreatedAt:  now,
		UpdatedAt:  now,
	})
	if err != nil {
		return ScheduleSet{}, err
	}

	return fromScheduleSetRow(row), nil
}

// Update reads the row, merges the patch over it, re-validates the whole,
// and writes back with a bumped updated_at (ARCHITECTURE D7).
func (s *ScheduleSetService) Update(ctx context.Context, id string, patch ScheduleSetPatch) (ScheduleSet, error) {
	current, err := s.Get(ctx, id)
	if err != nil {
		return ScheduleSet{}, err
	}

	merged := ScheduleSetInput{
		Name:       current.Name,
		StartsOn:   current.StartsOn,
		EndsOn:     current.EndsOn,
		ColorToken: current.ColorToken,
	}
	if patch.Name != nil {
		merged.Name = *patch.Name
	}
	if patch.StartsOn != nil {
		merged.StartsOn = *patch.StartsOn
	}
	if patch.EndsOn != nil {
		merged.EndsOn = *patch.EndsOn
	}
	if patch.ColorToken != nil {
		merged.ColorToken = *patch.ColorToken
	}
	merged.Name = sanitizeLine(merged.Name)
	if err := validateScheduleSet(merged); err != nil {
		return ScheduleSet{}, err
	}

	row, err := s.q.UpdateScheduleSet(ctx, generated.UpdateScheduleSetParams{
		Name:       merged.Name,
		StartsOn:   merged.StartsOn,
		EndsOn:     merged.EndsOn,
		ColorToken: merged.ColorToken,
		UpdatedAt:  formatStored(time.Now()),
		ID:         id,
	})
	if err != nil {
		return ScheduleSet{}, err
	}

	return fromScheduleSetRow(row), nil
}

// Detail composes the set with its live members in one read (the handler
// stays at one service call, ARCHITECTURE.md).
func (s *ScheduleSetService) Detail(ctx context.Context, id string) (ScheduleSetDetail, error) {
	set, err := s.Get(ctx, id)
	if err != nil {
		return ScheduleSetDetail{}, err
	}

	rows, err := s.q.ListEventsByScheduleSet(ctx, &set.ID)
	if err != nil {
		return ScheduleSetDetail{}, err
	}

	events := make([]Event, len(rows))
	for i, row := range rows {
		events[i] = fromRow(row)
	}

	return ScheduleSetDetail{Set: set, Events: events}, nil
}

// Delete is idempotent: it stamps deleted_at and opportunistically purges
// rows past retention. Members keep their link and stay hidden until
// purge, when ON DELETE SET NULL turns them back into singular events.
func (s *ScheduleSetService) Delete(ctx context.Context, id string) error {
	now := formatStored(time.Now())
	if err := s.q.SoftDeleteScheduleSet(ctx, generated.SoftDeleteScheduleSetParams{
		DeletedAt: &now,
		ID:        id,
	}); err != nil {
		return err
	}

	_, purgeErr := s.Purge(ctx, time.Now())
	logPurge("schedule_sets", purgeErr)

	return nil
}

// Restore clears deleted_at; a missing id is ErrNotFound, a live row is a
// successful no-op (the UPDATE still returns it).
func (s *ScheduleSetService) Restore(ctx context.Context, id string) (ScheduleSet, error) {
	row, err := s.q.RestoreScheduleSet(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ScheduleSet{}, ErrNotFound
	}
	if err != nil {
		return ScheduleSet{}, err
	}

	return fromScheduleSetRow(row), nil
}

func (s *ScheduleSetService) Purge(ctx context.Context, now time.Time) (int64, error) {
	cutoff := formatStored(now.Add(-SOFT_DELETE_RETENTION))
	return s.q.PurgeScheduleSetsDeletedBefore(ctx, &cutoff)
}

func validateScheduleSet(in ScheduleSetInput) error {
	fields := map[string]string{}
	switch {
	case in.Name == "":
		fields["name"] = "required"
	case len([]rune(in.Name)) > SCHEDULE_SET_NAME_MAX_CHAR:
		fields["name"] = fmt.Sprintf("must be at most %d characters", SCHEDULE_SET_NAME_MAX_CHAR)
	}

	if !validDay(in.StartsOn) {
		fields["starts_on"] = "required YYYY-MM-DD"
	}
	if !validDay(in.EndsOn) {
		fields["ends_on"] = "required YYYY-MM-DD"
	}
	if validDay(in.StartsOn) && validDay(in.EndsOn) && in.EndsOn < in.StartsOn {
		fields["ends_on"] = "must be on or after starts_on"
	}

	if in.ColorToken < 0 || in.ColorToken > SCHEDULE_SET_COLOR_MAX {
		fields["color_token"] = fmt.Sprintf("must be between 0 and %d", SCHEDULE_SET_COLOR_MAX)
	}

	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}

	return nil
}

func fromScheduleSetRow(row generated.ScheduleSet) ScheduleSet {
	return ScheduleSet{
		ID:         row.ID,
		Name:       row.Name,
		StartsOn:   row.StartsOn,
		EndsOn:     row.EndsOn,
		ColorToken: row.ColorToken,
		CreatedAt:  row.CreatedAt,
		UpdatedAt:  row.UpdatedAt,
	}
}
