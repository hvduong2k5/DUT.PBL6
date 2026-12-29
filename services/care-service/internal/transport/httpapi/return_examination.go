package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	"net/http"
)

type stableExaminationErrorsKey struct{}

// Opt in before auth/rate limiting, only for this additive route. Existing Care
// clients keep their historical envelope; the new API follows the shared Error.
func examinationStableErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), stableExaminationErrorsKey{}, true)))
	})
}

func (h *ReturnHandler) Examination(w http.ResponseWriter, r *http.Request) {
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
	if r.URL.RawQuery != "" || r.URL.ForceQuery || r.ContentLength != 0 || len(r.TransferEncoding) > 0 || r.URL.EscapedPath() != r.URL.Path || len(r.Header.Values("Idempotency-Key")) > 0 {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	caseID, _ := uuid.Parse(id)
	out, err := h.service.ReturnExamination(r.Context(), actor.ID, caseID, RequestID(r.Context()))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"data": out})
}
