package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

type DisposalProgressRepository interface {
	DisposalProgress(context.Context, uuid.UUID) (domain.ReturnDisposalProgress, error)
}

// ReturnDisposalHandler is a read-only staff view of Inventory's disposal attestations.
type ReturnDisposalHandler struct{ Repository DisposalProgressRepository }

func (h *ReturnDisposalHandler) Get(w http.ResponseWriter, r *http.Request) {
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
	value := chi.URLParam(r, "caseID")
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil || id.String() != value {
		writeDomainError(w, r, domain.ErrNotFound)
		return
	}
	if r.URL.RawQuery != "" || r.ContentLength > 0 || len(r.TransferEncoding) > 0 {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	progress, err := h.Repository.DisposalProgress(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeDomainError(w, r, err)
		} else {
			writeError(w, r, 500, "INTERNAL_ERROR", "The operation could not be completed", nil)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": progress})
}
