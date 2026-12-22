package handler

import (
	"net/http"

	"noted/internal/service"

	"github.com/go-chi/chi/v5"
)

// scheduleSetRequest is the POST /api/schedule-sets body (API.md).
// color_token is optional and defaults to 0.
type scheduleSetRequest struct {
	Name       string `json:"name"`
	StartsOn   string `json:"starts_on"`
	EndsOn     string `json:"ends_on"`
	ColorToken *int64 `json:"color_token"`
}

// scheduleSetPatchRequest: every field optional; absent keeps the stored
// value (API.md PATCH).
type scheduleSetPatchRequest struct {
	Name       *string `json:"name"`
	StartsOn   *string `json:"starts_on"`
	EndsOn     *string `json:"ends_on"`
	ColorToken *int64  `json:"color_token"`
}

type scheduleSetJSON struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	StartsOn   string `json:"starts_on"`
	EndsOn     string `json:"ends_on"`
	ColorToken int64  `json:"color_token"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

type scheduleSetsListResponse struct {
	Data []scheduleSetJSON `json:"data"`
}

// scheduleSetDetailJSON is the set object plus its member events at the
// same level (API.md GET /api/schedule-sets/:id).
type scheduleSetDetailJSON struct {
	scheduleSetJSON
	Events []eventJSON `json:"events"`
}

func (h *Handler) ListScheduleSets(w http.ResponseWriter, r *http.Request) {
	sets, err := h.scheduleSets.List(r.Context())
	if err != nil {
		writeServiceError(w, err, "list schedule sets")
		return
	}

	data := make([]scheduleSetJSON, len(sets))
	for i, set := range sets {
		data[i] = toScheduleSetJSON(set)
	}
	WriteJSON(w, http.StatusOK, scheduleSetsListResponse{Data: data})
}

func (h *Handler) GetScheduleSet(w http.ResponseWriter, r *http.Request) {
	detail, err := h.scheduleSets.Detail(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceError(w, err, "get schedule set")
		return
	}

	WriteJSON(w, http.StatusOK, toScheduleSetDetailJSON(detail))
}

func (h *Handler) CreateScheduleSet(w http.ResponseWriter, r *http.Request) {
	var req scheduleSetRequest
	if !DecodeJSON(w, r, &req) {
		return
	}

	color := int64(0)
	if req.ColorToken != nil {
		color = *req.ColorToken
	}

	set, err := h.scheduleSets.Create(r.Context(), service.ScheduleSetInput{
		Name:       req.Name,
		StartsOn:   req.StartsOn,
		EndsOn:     req.EndsOn,
		ColorToken: color,
	})
	if err != nil {
		writeServiceError(w, err, "create schedule set")
		return
	}

	WriteJSON(w, http.StatusCreated, toScheduleSetJSON(set))
}

func (h *Handler) UpdateScheduleSet(w http.ResponseWriter, r *http.Request) {
	var req scheduleSetPatchRequest
	if !DecodeJSON(w, r, &req) {
		return
	}
	if req.Name == nil && req.StartsOn == nil && req.EndsOn == nil && req.ColorToken == nil {
		writeFieldError(w, "body", "at least one field required")
		return
	}

	set, err := h.scheduleSets.Update(r.Context(), chi.URLParam(r, "id"), service.ScheduleSetPatch{
		Name:       req.Name,
		StartsOn:   req.StartsOn,
		EndsOn:     req.EndsOn,
		ColorToken: req.ColorToken,
	})
	if err != nil {
		writeServiceError(w, err, "update schedule set")
		return
	}

	WriteJSON(w, http.StatusOK, toScheduleSetJSON(set))
}

// DeleteScheduleSet: idempotent 204; members survive until the 30d purge
// detaches them (PLAN-calendar-schedule-sets.md).
func (h *Handler) DeleteScheduleSet(w http.ResponseWriter, r *http.Request) {
	if err := h.scheduleSets.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeServiceError(w, err, "delete schedule set")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) RestoreScheduleSet(w http.ResponseWriter, r *http.Request) {
	set, err := h.scheduleSets.Restore(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceError(w, err, "restore schedule set")
		return
	}

	WriteJSON(w, http.StatusOK, toScheduleSetJSON(set))
}

func toScheduleSetJSON(s service.ScheduleSet) scheduleSetJSON {
	return scheduleSetJSON{
		ID:         s.ID,
		Name:       s.Name,
		StartsOn:   s.StartsOn,
		EndsOn:     s.EndsOn,
		ColorToken: s.ColorToken,
		CreatedAt:  s.CreatedAt,
		UpdatedAt:  s.UpdatedAt,
	}
}

func toScheduleSetDetailJSON(d service.ScheduleSetDetail) scheduleSetDetailJSON {
	events := make([]eventJSON, len(d.Events))
	for i, event := range d.Events {
		events[i] = toEventJSON(event)
	}

	return scheduleSetDetailJSON{
		scheduleSetJSON: toScheduleSetJSON(d.Set),
		Events:          events,
	}
}
