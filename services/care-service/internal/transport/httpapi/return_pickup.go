package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

type ReturnPickupRepository interface {
	ReturnPickupStatus(context.Context, uuid.UUID, uuid.UUID) (domain.PickupRecoveryStatus, error)
	RetryReturnPickup(context.Context, uuid.UUID, uuid.UUID, int, string, string) (domain.PickupRecoveryStatus, error)
}

type ReturnPickupHandler struct{ Repository ReturnPickupRepository }

func (h *ReturnPickupHandler) invoke(w http.ResponseWriter, r *http.Request, retry bool) {
	w.Header().Set("Cache-Control", "no-store")
	actor, ok := AuthenticatedActor(r.Context())
	if !ok {
		writeError(w, r, 401, "UNAUTHENTICATED", "Authentication is required", nil)
		return
	}
	if actor.PrincipalType != "EMPLOYEE" || !hasPermission(actor, "RETURN_CASE_VIEW") || retry && !hasPermission(actor, "RETURN_CASE_DECIDE") {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}
	value := chi.URLParam(r, "caseID")
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil || id.String() != value {
		writeDomainError(w, r, domain.ErrNotFound)
		return
	}
	if r.URL.RawQuery != "" {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	var status domain.PickupRecoveryStatus
	if retry {
		if len(r.Header.Values("Idempotency-Key")) != 1 {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
		// Same strict bounded reason/revision envelope as other reviewed Return jobs.
		reason, revision, decodeErr := decodeIntakeCommand(w, r, true)
		if decodeErr != nil {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
		status, err = h.Repository.RetryReturnPickup(r.Context(), id, actor.ID, revision, reason, r.Header.Get("Idempotency-Key"))
	} else {
		if r.ContentLength > 0 || len(r.TransferEncoding) > 0 {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
		status, err = h.Repository.ReturnPickupStatus(r.Context(), id, actor.ID)
	}
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrInvalidArgument) || errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrIdempotencyConflict) || errors.Is(err, domain.ErrForbidden) {
			writeDomainError(w, r, err)
		} else {
			writeError(w, r, 500, "INTERNAL_ERROR", "The operation could not be completed", nil)
		}
		return
	}
	code := http.StatusOK
	if retry && status.Status != "CONFIRMED" {
		code = http.StatusAccepted
	}
	writeJSON(w, code, map[string]any{"data": status})
}

func (h *ReturnPickupHandler) Get(w http.ResponseWriter, r *http.Request)   { h.invoke(w, r, false) }
func (h *ReturnPickupHandler) Retry(w http.ResponseWriter, r *http.Request) { h.invoke(w, r, true) }
