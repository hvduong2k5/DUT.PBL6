package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"io"
	"mime"
	"net/http"
)

type IntakeCancellationRepository interface {
	IntakeReleaseStatus(context.Context, uuid.UUID) (domain.IntakeReleaseStatus, error)
	RequestIntakeRelease(context.Context, uuid.UUID, uuid.UUID, string, string) (domain.IntakeReleaseStatus, error)
	RetryIntakeRelease(context.Context, uuid.UUID, uuid.UUID, int, string, string) (domain.IntakeReleaseStatus, error)
}
type IntakeCancellationHandler struct{ Repository IntakeCancellationRepository }

func (h *IntakeCancellationHandler) invoke(w http.ResponseWriter, r *http.Request, action string) {
	w.Header().Set("Cache-Control", "no-store")
	a, ok := AuthenticatedActor(r.Context())
	if !ok {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}
	if a.PrincipalType != "EMPLOYEE" || !hasPermission(a, "RETURN_CASE_VIEW") || action != "GET" && !hasPermission(a, "RETURN_CASE_REVIEW") {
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
	var s domain.IntakeReleaseStatus
	if action == "GET" {
		s, err = h.Repository.IntakeReleaseStatus(r.Context(), id)
	} else {
		if len(r.Header.Values("Idempotency-Key")) != 1 {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
		reason, revision, e := decodeIntakeCommand(w, r, action == "RETRY")
		if e != nil {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
		if action == "RETRY" {
			s, err = h.Repository.RetryIntakeRelease(r.Context(), id, a.ID, revision, reason, r.Header.Get("Idempotency-Key"))
		} else {
			s, err = h.Repository.RequestIntakeRelease(r.Context(), id, a.ID, reason, r.Header.Get("Idempotency-Key"))
		}
	}
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrInvalidArgument) || errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrIdempotencyConflict) || errors.Is(err, domain.ErrForbidden) {
			writeDomainError(w, r, err)
		} else {
			writeError(w, r, 500, "INTERNAL_ERROR", "The operation could not be completed", nil)
		}
		return
	}
	code := 200
	if action != "GET" && s.Status != "CONFIRMED" {
		code = 202
	}
	writeJSON(w, code, map[string]any{"data": s})
}
func (h *IntakeCancellationHandler) Get(w http.ResponseWriter, r *http.Request) {
	h.invoke(w, r, "GET")
}
func (h *IntakeCancellationHandler) Request(w http.ResponseWriter, r *http.Request) {
	h.invoke(w, r, "REQUEST")
}
func (h *IntakeCancellationHandler) Retry(w http.ResponseWriter, r *http.Request) {
	h.invoke(w, r, "RETRY")
}

func decodeIntakeCommand(w http.ResponseWriter, r *http.Request, retry bool) (string, int, error) {
	t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || t != "application/json" {
		return "", 0, domain.ErrInvalidArgument
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return "", 0, domain.ErrInvalidArgument
	}
	var reason string
	var revision int
	seen := map[string]bool{}
	for d.More() {
		token, err = d.Token()
		name, ok := token.(string)
		if err != nil || !ok || seen[name] || name != "reason" && (!retry || name != "expected_revision") {
			return "", 0, domain.ErrInvalidArgument
		}
		seen[name] = true
		if name == "reason" {
			err = d.Decode(&reason)
		} else {
			err = d.Decode(&revision)
		}
		if err != nil {
			return "", 0, err
		}
	}
	if token, err = d.Token(); err != nil || token != json.Delim('}') || !seen["reason"] || retry && (!seen["expected_revision"] || revision < 1) {
		return "", 0, domain.ErrInvalidArgument
	}
	if _, err = d.Token(); err != io.EOF {
		return "", 0, domain.ErrInvalidArgument
	}
	return reason, revision, nil
}
