// Package service holds domain rules that outlive HTTP: validation, link
// integrity, and balance math (ARCHITECTURE.md). Handlers never see sqlc
// types — Event is the boundary view.
package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/google/uuid"

	"noted/internal/database/generated"
)

const TITLE_MAX_CHAR = 200

// titleTooLong: shared title-ceiling message (events, notes, tasks all
// cap titles at TITLE_MAX_CHAR).
func titleTooLong() string {
	return fmt.Sprintf("must be at most %d characters", TITLE_MAX_CHAR)
}

// SOFT_DELETE_RETENTION: how long a soft-deleted row waits before purge
// removes it for real (DOMAIN.md). Boot runs the purge; Delete triggers it
// opportunistically for its own table.
const SOFT_DELETE_RETENTION = 30 * 24 * time.Hour

// ValidationError carries per-field messages straight into the frozen
// 400 envelope (API.md); the handler maps Fields without re-deriving them.
type ValidationError struct {
	Fields map[string]string
}

// just error implementation
func (e *ValidationError) Error() string { return "validation failed" }

// ErrNotFound: the handler maps it to the 404 envelope.
var ErrNotFound = errors.New("not found")

// EventInput is a fully-resolved event: a create payload, or a PATCH row
// after the service merged it over the stored one. Times are instants;
// storage normalizes them to whole-second UTC strings. Optional fields
// use "" for "no value" — resolved to SQL NULL at the write boundary.
// Recurrence fields only carry meaning when ScheduleSetID is set;
// normalizeRecurrence clears them otherwise.
type EventInput struct {
	Title          string
	StartsAt       time.Time
	EndsAt         time.Time
	Description    string
	NoteID         string
	ScheduleSetID  string
	RecurFreq      string
	RecurInterval  int
	RecurDays      []int
	RecurStartTime string
	RecurEndTime   string
	MasterEventID  string
}

// EventPatch: a nil field keeps the stored value (API.md PATCH partial).
type EventPatch struct {
	Title          *string
	StartsAt       *time.Time
	EndsAt         *time.Time
	Description    *string
	NoteID         *string
	ScheduleSetID  *string
	RecurFreq      *string
	RecurInterval  *int
	RecurDays      *[]int
	RecurStartTime *string
	RecurEndTime   *string
	MasterEventID  *string
}

// Event is the domain view of a row. Times stay as the stored RFC3339
// UTC strings: they are already the wire format, so the read path never
// re-parses them. OccurrenceDate is set only on expanded virtual
// occurrences (the row id then points at the recurring master).
type Event struct {
	ID             string
	Title          string
	StartsAt       string
	EndsAt         string
	Description    *string
	NoteID         *string
	CreatedAt      string
	UpdatedAt      string
	ScheduleSetID  *string
	RecurFreq      *string
	RecurInterval  int
	RecurDays      []int
	RecurStartTime *string
	RecurEndTime   *string
	MasterEventID  *string
	OccurrenceDate *string
}

type EventService struct {
	q *generated.Queries
}

func NewEventService(q *generated.Queries) *EventService {
	return &EventService{q: q}
}

// List returns the events a grid range must render. Recurring masters are
// expanded into virtual occurrences (the row id stays the master's; the
// occurrence date rides along); singular rows, set members, and detached
// exceptions pass through. A master's set must be live, and an exception
// suppresses exactly its own date.
func (s *EventService) List(ctx context.Context, from, to time.Time) ([]Event, error) {
	setRows, err := s.q.ListScheduleSets(ctx)
	if err != nil {
		return nil, err
	}
	sets := make(map[string]ScheduleSet, len(setRows))
	for _, row := range setRows {
		sets[row.ID] = fromScheduleSetRow(row)
	}

	rows, err := s.q.ListEventsForRange(ctx, generated.ListEventsForRangeParams{
		FromTime: formatStored(from),
		ToTime:   formatStored(to),
	})
	if err != nil {
		return nil, err
	}

	events := make([]Event, 0, len(rows))
	suppressed := make(map[string]map[string]bool)
	for _, row := range rows {
		if derefString(row.RecurFreq) != "" {
			continue // recurring master: only its occurrences render
		}
		if setID := derefString(row.ScheduleSetID); setID != "" {
			if _, live := sets[setID]; !live {
				continue // member of a soft-deleted set
			}
		}

		event := fromRow(row)
		events = append(events, event)
		if event.MasterEventID == nil {
			continue
		}
		starts, err := parseStored(event.StartsAt)
		if err != nil {
			continue
		}
		date := starts.In(time.Local).Format(DATE_FORMAT)
		if suppressed[*event.MasterEventID] == nil {
			suppressed[*event.MasterEventID] = map[string]bool{}
		}
		suppressed[*event.MasterEventID][date] = true
	}

	for _, row := range rows {
		if derefString(row.RecurFreq) == "" {
			continue
		}
		set := sets[derefString(row.ScheduleSetID)]
		starts, err := parseStored(row.StartsAt)
		if err != nil {
			continue
		}
		rule := RecurrenceRule{
			Freq:      derefString(row.RecurFreq),
			Interval:  int(row.RecurInterval),
			Days:      parseRecurDays(row.RecurDays),
			StartsAt:  starts,
			StartTime: derefString(row.RecurStartTime),
			EndTime:   derefString(row.RecurEndTime),
		}
		master := fromRow(row)
		for _, occurrence := range expandRecurrence(rule, set.StartsOn, set.EndsOn, from, to, time.Local) {
			date := occurrence.StartsAt.Format(DATE_FORMAT)
			if suppressed[master.ID][date] {
				continue
			}
			expanded := master
			expanded.StartsAt = formatStored(occurrence.StartsAt)
			expanded.EndsAt = formatStored(occurrence.EndsAt)
			expanded.OccurrenceDate = &date
			events = append(events, expanded)
		}
	}

	sort.SliceStable(events, func(i, j int) bool {
		if events[i].StartsAt != events[j].StartsAt {
			return events[i].StartsAt < events[j].StartsAt
		}
		return events[i].ID < events[j].ID
	})

	return events, nil
}

func (s *EventService) Create(ctx context.Context, in EventInput) (Event, error) {
	in.Title = sanitizeLine(in.Title)
	in.Description = sanitizeBody(in.Description)
	normalizeRecurrence(&in)
	if err := s.validate(ctx, in, linkScope{note: true, scheduleSet: true, master: true}); err != nil {
		return Event{}, err
	}

	now := formatStored(time.Now())
	row, err := s.q.CreateEvent(ctx, generated.CreateEventParams{
		ID:             uuid.NewString(),
		Title:          in.Title,
		StartsAt:       formatStored(in.StartsAt),
		EndsAt:         formatStored(in.EndsAt),
		Description:    nullIfEmpty(in.Description),
		NoteID:         nullIfEmpty(in.NoteID),
		ScheduleSetID:  nullIfEmpty(in.ScheduleSetID),
		RecurFreq:      nullIfEmpty(in.RecurFreq),
		RecurInterval:  int64(in.RecurInterval),
		RecurDays:      nullIfEmpty(formatRecurDays(in.RecurDays)),
		RecurStartTime: nullIfEmpty(in.RecurStartTime),
		RecurEndTime:   nullIfEmpty(in.RecurEndTime),
		MasterEventID:  nullIfEmpty(in.MasterEventID),
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		return Event{}, err
	}

	return fromRow(row), nil
}

// Update reads the row, merges the patch over it, re-validates the whole
// (the full-column UpdateEvent query wants every value anyway), and
// writes back with a bumped updated_at.
func (s *EventService) Update(ctx context.Context, id string, patch EventPatch) (Event, error) {
	row, err := s.q.GetEvent(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, err
	}

	merged, err := mergePatch(row, patch)
	if err != nil {
		return Event{}, err
	}
	merged.Title = sanitizeLine(merged.Title)
	merged.Description = sanitizeBody(merged.Description)
	normalizeRecurrence(&merged)
	if merged.MasterEventID == id {
		return Event{}, &ValidationError{Fields: map[string]string{
			"master_event_id": "must not reference itself",
		}}
	}
	if err := s.validate(ctx, merged, linkScope{
		note:        changedLink(patch.NoteID, row.NoteID),
		scheduleSet: changedLink(patch.ScheduleSetID, row.ScheduleSetID),
		master:      changedLink(patch.MasterEventID, row.MasterEventID),
	}); err != nil {
		return Event{}, err
	}

	updated, err := s.q.UpdateEvent(ctx, generated.UpdateEventParams{
		ID:             id,
		Title:          merged.Title,
		StartsAt:       formatStored(merged.StartsAt),
		EndsAt:         formatStored(merged.EndsAt),
		Description:    nullIfEmpty(merged.Description),
		NoteID:         nullIfEmpty(merged.NoteID),
		ScheduleSetID:  nullIfEmpty(merged.ScheduleSetID),
		RecurFreq:      nullIfEmpty(merged.RecurFreq),
		RecurInterval:  int64(merged.RecurInterval),
		RecurDays:      nullIfEmpty(formatRecurDays(merged.RecurDays)),
		RecurStartTime: nullIfEmpty(merged.RecurStartTime),
		RecurEndTime:   nullIfEmpty(merged.RecurEndTime),
		MasterEventID:  nullIfEmpty(merged.MasterEventID),
		UpdatedAt:      formatStored(time.Now()),
	})
	if err != nil {
		return Event{}, err
	}

	return fromRow(updated), nil
}

// Delete is idempotent: it stamps deleted_at (204 backs the Undo toast)
// and opportunistically purges rows past retention. Links stay intact
// until purge, when ON DELETE SET NULL nulls inbound task and transaction
// links (DATABASE.md) — no cascade, peers survive. A purge failure never
// fails the delete; boot retries.
func (s *EventService) Delete(ctx context.Context, id string) error {
	now := formatStored(time.Now())
	if err := s.q.SoftDeleteEvent(ctx, generated.SoftDeleteEventParams{
		DeletedAt: &now,
		ID:        id,
	}); err != nil {
		return err
	}

	_, purgeErr := s.Purge(ctx, time.Now())
	logPurge("events", purgeErr)

	return nil
}

// Restore clears deleted_at; a missing id is ErrNotFound, a live row is a
// successful no-op (the UPDATE still returns it).
func (s *EventService) Restore(ctx context.Context, id string) (Event, error) {
	row, err := s.q.RestoreEvent(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, err
	}

	return fromRow(row), nil
}

// ListDeleted feeds GET /api/events?trash=1.
func (s *EventService) ListDeleted(ctx context.Context) ([]Event, error) {
	rows, err := s.q.ListDeletedEvents(ctx)
	if err != nil {
		return nil, err
	}

	events := make([]Event, len(rows))
	for i, row := range rows {
		events[i] = fromRow(row)
	}

	return events, nil
}

// Purge hard-deletes rows soft-deleted before the retention cutoff and
// reports how many went. Boot calls it for every domain table.
func (s *EventService) Purge(ctx context.Context, now time.Time) (int64, error) {
	cutoff := formatStored(now.Add(-SOFT_DELETE_RETENTION))
	return s.q.PurgeEventsDeletedBefore(ctx, &cutoff)
}

func (s *EventService) validate(ctx context.Context, in EventInput, scope linkScope) error {
	fields := map[string]string{}
	switch {
	case in.Title == "":
		fields["title"] = "required"
	case len([]rune(in.Title)) > TITLE_MAX_CHAR:
		fields["title"] = titleTooLong()
	}

	if !in.EndsAt.After(in.StartsAt) {
		fields["ends_at"] = "must be after starts_at"
	}

	if scope.note {
		if err := s.validateNoteLink(ctx, fields, in.NoteID); err != nil {
			return err
		}
	}
	if scope.scheduleSet {
		if err := s.validateScheduleSetLink(ctx, fields, in.ScheduleSetID); err != nil {
			return err
		}
	}
	if scope.master {
		if err := s.validateMasterLink(ctx, fields, in); err != nil {
			return err
		}
	}
	validateRecurrenceFields(fields, in)

	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}

	return nil
}

// validateNoteLink records "unknown note" for a non-empty link id; a
// storage failure aborts validation with the raw error (writeServiceError
// maps it to the generic 500).
func (s *EventService) validateNoteLink(ctx context.Context, fields map[string]string, noteID string) error {
	if noteID == "" {
		return nil
	}

	_, err := s.q.GetNote(ctx, noteID)
	if errors.Is(err, sql.ErrNoRows) {
		fields["note_id"] = "unknown note"
		return nil
	}
	if err != nil {
		return err
	}

	return nil
}

// validateScheduleSetLink: a new or changed set link must point at a live
// set. An unchanged stored link is never re-checked, so an event whose set
// sits in the trash stays editable (API.md link re-validation, F9).
func (s *EventService) validateScheduleSetLink(ctx context.Context, fields map[string]string, setID string) error {
	if setID == "" {
		return nil
	}

	_, err := s.q.GetScheduleSet(ctx, setID)
	if errors.Is(err, sql.ErrNoRows) {
		fields["schedule_set_id"] = "unknown schedule set"
		return nil
	}
	if err != nil {
		return err
	}

	return nil
}

// validateMasterLink: a detached exception must point at a live, recurring
// event in the same set (PLAN-calendar-schedule-sets.md).
func (s *EventService) validateMasterLink(ctx context.Context, fields map[string]string, in EventInput) error {
	if in.MasterEventID == "" {
		return nil
	}

	row, err := s.q.GetEvent(ctx, in.MasterEventID)
	if errors.Is(err, sql.ErrNoRows) {
		fields["master_event_id"] = "unknown event"
		return nil
	}
	if err != nil {
		return err
	}
	if row.RecurFreq == nil || *row.RecurFreq == "" {
		fields["master_event_id"] = "master is not recurring"
		return nil
	}
	if derefString(row.ScheduleSetID) != in.ScheduleSetID {
		fields["master_event_id"] = "master is in another schedule set"
	}

	return nil
}

// validateRecurrenceFields checks the rule matrix after normalization.
// Recurrence exists only inside a set; a detached exception replaces one
// occurrence and carries no rule of its own.
func validateRecurrenceFields(fields map[string]string, in EventInput) {
	if in.MasterEventID != "" {
		if in.RecurFreq != "" {
			fields["recur_freq"] = "not allowed on a detached exception"
		}
		if in.ScheduleSetID == "" {
			fields["master_event_id"] = "requires schedule_set_id"
		}
		return
	}

	if in.RecurFreq == "" {
		return
	}
	if in.ScheduleSetID == "" {
		fields["schedule_set_id"] = "required for a recurring event"
	}

	switch in.RecurFreq {
	case RECUR_WEEKLY, RECUR_MONTHLY:
	default:
		fields["recur_freq"] = "must be weekly or monthly"
	}

	if in.RecurInterval < RECUR_INTERVAL_MIN || in.RecurInterval > RECUR_INTERVAL_MAX {
		fields["recur_interval"] = fmt.Sprintf("must be between %d and %d", RECUR_INTERVAL_MIN, RECUR_INTERVAL_MAX)
	}

	dayMax := 7
	if in.RecurFreq == RECUR_MONTHLY {
		dayMax = 31
	}
	if len(in.RecurDays) == 0 {
		fields["recur_days"] = "required"
	}
	for _, day := range in.RecurDays {
		if day < 1 || day > dayMax {
			fields["recur_days"] = fmt.Sprintf("days must be between 1 and %d", dayMax)
			break
		}
	}

	startMinute, startOK := parseClock(in.RecurStartTime)
	endMinute, endOK := parseClock(in.RecurEndTime)
	if !startOK {
		fields["recur_start_time"] = "required HH:MM"
	}
	if !endOK {
		fields["recur_end_time"] = "required HH:MM"
	}
	if startOK && endOK && endMinute <= startMinute {
		fields["recur_end_time"] = "must be after recur_start_time"
	}
}

// normalizeRecurrence makes the rule canonical before validation: days are
// sorted and deduped, an absent interval defaults to 1, and a cleared
// frequency drops the rule details (clearing freq is how a series member
// becomes a plain event in its set).
func normalizeRecurrence(in *EventInput) {
	in.RecurDays = normalizeDays(in.RecurDays)
	if in.RecurFreq == "" {
		in.RecurInterval = RECUR_INTERVAL_MIN
		in.RecurDays = nil
		in.RecurStartTime = ""
		in.RecurEndTime = ""

		return
	}
	if in.RecurInterval == 0 {
		in.RecurInterval = RECUR_INTERVAL_MIN
	}
}

// mergePatch fails only when a stored time is corrupt (parse error) —
// rows we wrote ourselves are always whole-second RFC3339.
func mergePatch(row generated.Event, patch EventPatch) (EventInput, error) {
	starts, err := parseStored(row.StartsAt)
	if err != nil {
		return EventInput{}, err
	}
	ends, err := parseStored(row.EndsAt)
	if err != nil {
		return EventInput{}, err
	}

	in := EventInput{
		Title:          row.Title,
		StartsAt:       starts,
		EndsAt:         ends,
		Description:    derefString(row.Description),
		NoteID:         derefString(row.NoteID),
		ScheduleSetID:  derefString(row.ScheduleSetID),
		RecurFreq:      derefString(row.RecurFreq),
		RecurInterval:  int(row.RecurInterval),
		RecurDays:      parseRecurDays(row.RecurDays),
		RecurStartTime: derefString(row.RecurStartTime),
		RecurEndTime:   derefString(row.RecurEndTime),
		MasterEventID:  derefString(row.MasterEventID),
	}

	if patch.Title != nil {
		in.Title = *patch.Title
	}
	if patch.StartsAt != nil {
		in.StartsAt = *patch.StartsAt
	}
	if patch.EndsAt != nil {
		in.EndsAt = *patch.EndsAt
	}
	if patch.Description != nil {
		in.Description = *patch.Description
	}
	if patch.NoteID != nil {
		in.NoteID = *patch.NoteID
	}
	if patch.ScheduleSetID != nil {
		in.ScheduleSetID = *patch.ScheduleSetID
	}
	if patch.RecurFreq != nil {
		in.RecurFreq = *patch.RecurFreq
	}
	if patch.RecurInterval != nil {
		in.RecurInterval = *patch.RecurInterval
	}
	if patch.RecurDays != nil {
		in.RecurDays = *patch.RecurDays
	}
	if patch.RecurStartTime != nil {
		in.RecurStartTime = *patch.RecurStartTime
	}
	if patch.RecurEndTime != nil {
		in.RecurEndTime = *patch.RecurEndTime
	}
	if patch.MasterEventID != nil {
		in.MasterEventID = *patch.MasterEventID
	}
	return in, nil
}

// formatStored: whole-second UTC so the string-compare range query in
// ListEventsBetween stays ordered — mixed fractional-second formats
// break lexicographic comparison ("00Z" > "00.500Z").
func formatStored(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func parseStored(s string) (time.Time, error) {
	return time.Parse(time.RFC3339, s)
}

// logPurge: a purge failure never fails the delete (boot retries it), but
// it must not vanish silently either — surface it to the host log with a
// stable prefix so an operator can spot a stuck retention window.
func logPurge(table string, err error) {
	if err != nil {
		slog.Warn("purge", "table", table, "err", err)
	}
}

// derefString: nil → "", a resolved "no value" for the plain-string
// service inputs. "" means absent link/date/memo at the boundary.
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// nullIfEmpty: the write-boundary half — "" → SQL NULL for the nullable
// columns sqlc generates as *string.
func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func fromRow(row generated.Event) Event {
	return Event{
		ID:             row.ID,
		Title:          row.Title,
		StartsAt:       row.StartsAt,
		EndsAt:         row.EndsAt,
		Description:    row.Description,
		NoteID:         row.NoteID,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
		ScheduleSetID:  row.ScheduleSetID,
		RecurFreq:      row.RecurFreq,
		RecurInterval:  int(row.RecurInterval),
		RecurDays:      parseRecurDays(row.RecurDays),
		RecurStartTime: row.RecurStartTime,
		RecurEndTime:   row.RecurEndTime,
		MasterEventID:  row.MasterEventID,
	}
}
