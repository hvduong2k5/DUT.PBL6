package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/returns"
	"net/http"
)

type ReplacementHandler struct {
	Repository interface {
		ReplacementQueue(context.Context, uuid.UUID) ([]returns.Replacement, error)
		Replacement(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, string, string) error
	}
}

func (h *ReplacementHandler) Queue(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := AuthenticatedActor(r.Context())
	if ok && a.ReplacementWarehouseNotConfigured {
		writeError(w, r, 503, "REPLACEMENT_WAREHOUSE_NOT_CONFIGURED", "CARE_QA_REPLACEMENT_WAREHOUSE_ID is not configured", nil)
		return
	}
	if !ok || a.PrincipalType != "EMPLOYEE" || a.ReplacementWarehouse == uuid.Nil {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}
	if r.URL.RawQuery != "" {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	items, err := h.Repository.ReplacementQueue(r.Context(), a.ReplacementWarehouse)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if items == nil {
		items = []returns.Replacement{}
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": len(items)})
}
func (h *ReplacementHandler) Issue(w http.ResponseWriter, r *http.Request)   { h.act(w, r, false) }
func (h *ReplacementHandler) Confirm(w http.ResponseWriter, r *http.Request) { h.act(w, r, true) }
func (h *ReplacementHandler) act(w http.ResponseWriter, r *http.Request, owner bool) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := AuthenticatedActor(r.Context())
	if ok && !owner && a.ReplacementWarehouseNotConfigured {
		writeError(w, r, 503, "REPLACEMENT_WAREHOUSE_NOT_CONFIGURED", "CARE_QA_REPLACEMENT_WAREHOUSE_ID is not configured", nil)
		return
	}
	if !ok || (!owner && (a.PrincipalType != "EMPLOYEE" || a.ReplacementWarehouse == uuid.Nil)) {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "caseID"))
	if err != nil || id == uuid.Nil || r.URL.RawQuery != "" {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	raw := r.Header.Get("Idempotency-Key")
	key, err := uuid.Parse(raw)
	if err != nil || key == uuid.Nil || key.String() != raw || len(r.Header.Values("Idempotency-Key")) != 1 {
		writeError(w, r, 400, "IDEMPOTENCY_KEY_REQUIRED", "Use a UUID command key", nil)
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(w, r, &body); err != nil || (owner && body.Action != "CONFIRM") || (!owner && body.Action != "PACK" && body.Action != "DISPATCH") {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	if err := h.Repository.Replacement(r.Context(), id, a.ID, a.ReplacementWarehouse, key, body.Action, RequestID(r.Context())); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"action": body.Action, "case_id": id})
}
