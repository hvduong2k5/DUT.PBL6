package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
	"io"
	"mime"
	"net/http"
)

func (h *ReturnHandler) InspectionRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	actor, ok := AuthenticatedActor(r.Context())
	if !ok {
		writeError(w, r, 401, "UNAUTHENTICATED", "Authentication is required", nil)
		return
	}
	register := r.Method == http.MethodPost
	if actor.PrincipalType != "EMPLOYEE" || !hasPermission(actor, "RETURN_CASE_VIEW") || (register && !hasPermission(actor, "RETURN_CASE_REVIEW")) {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}
	rawID := chi.URLParam(r, "caseID")
	if !inspection.UUID(rawID) {
		writeDomainError(w, r, domain.ErrNotFound)
		return
	}
	caseID, _ := uuid.Parse(rawID)
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	var decisionID uuid.UUID
	key := ""
	if register {
		key = r.Header.Get("Idempotency-Key")
		if len(r.Header.Values("Idempotency-Key")) != 1 || !inspection.Key(key) {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
		media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if e != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
			writeError(w, r, 415, "UNSUPPORTED_MEDIA_TYPE", "JSON is required", nil)
			return
		}
		raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
		if e != nil {
			var oversized *http.MaxBytesError
			if errors.As(e, &oversized) {
				writeError(w, r, 413, "REQUEST_TOO_LARGE", "Request exceeds supported size", nil)
			} else {
				writeDomainError(w, r, domain.ErrInvalidArgument)
			}
			return
		}
		var body map[string]json.RawMessage
		var id string
		if inspection.UniqueJSON(raw) != nil || json.Unmarshal(raw, &body) != nil || len(body) != 1 || json.Unmarshal(body["decision_id"], &id) != nil || !inspection.UUID(id) || bytes.Equal(bytes.TrimSpace(body["decision_id"]), []byte("null")) {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
		decisionID, _ = uuid.Parse(id)
	} else if r.ContentLength > 0 || len(r.TransferEncoding) > 0 {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	out, created, e := h.service.InspectionRequest(r.Context(), actor.ID, caseID, decisionID, key, RequestID(r.Context()), register)
	if e != nil {
		writeDomainError(w, r, e)
		return
	}
	status := 200
	if created {
		status = 201
	}
	writeJSON(w, status, map[string]any{"data": out})
}
