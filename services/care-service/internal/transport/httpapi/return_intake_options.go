package httpapi

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/omamx/care-service/internal/domain"
)

func (h *ReturnHandler) IntakeOptions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	actor, ok := AuthenticatedActor(r.Context())
	if !ok {
		writeError(w, r, 401, "UNAUTHENTICATED", "Authentication is required", nil)
		return
	}
	if r.URL.RawQuery != "" || r.ContentLength > 0 || len(r.TransferEncoding) > 0 {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	// HTTP/2 may carry a body without Content-Length or Transfer-Encoding.
	// Read at most one byte; the server read timeout still bounds a slow sender.
	if r.Body != nil {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1))
		if err != nil || len(body) != 0 {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
	}
	value, err := h.service.IntakeOptions(r.Context(), actor.ID, chi.URLParam(r, "orderID"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": value})
}
