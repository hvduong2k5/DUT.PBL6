package httpapi

import (
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	"net/http"
)

func (h *ReturnHandler) Custody(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	actor, ok := AuthenticatedActor(r.Context())
	if !ok {
		writeError(w, r, 401, "UNAUTHENTICATED", "Authentication is required", nil)
		return
	}
	if actor.PrincipalType != "EMPLOYEE" || !hasPermission(actor, "RETURN_CASE_VIEW") {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}
	id := chi.URLParam(r, "caseID")
	if !inspection.UUID(id) {
		writeDomainError(w, r, domain.ErrNotFound)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery || r.ContentLength > 0 || len(r.TransferEncoding) > 0 || r.URL.EscapedPath() != r.URL.Path {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	caseID, _ := uuid.Parse(id)
	out, e := h.service.ReturnCustody(r.Context(), actor.ID, caseID, RequestID(r.Context()))
	if e != nil {
		writeDomainError(w, r, e)
		return
	}
	writeJSON(w, 200, map[string]any{"data": out})
}
