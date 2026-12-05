package httpapi

import (
	"crypto/subtle"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"net/http"
)

func returnCancellation(cfg RouterConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !cfg.ReturnCancellationEnabled {
			writeDomainError(w, r, domain.ErrNotFound)
			return
		}
		if len(cfg.ReturnCancellationToken) < 32 || cfg.ReturnCancellationToken == cfg.InternalToken || cfg.ReturnCancellationToken == cfg.ReturnHoldToken || len(r.Header.Values("X-Internal-Token")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(cfg.ReturnCancellationToken)) != 1 {
			writeError(w, r, 401, "UNAUTHENTICATED", "Service credential required", nil)
			return
		}
		value := chi.URLParam(r, "caseID")
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil || id.String() != value || r.URL.RawQuery != "" {
			writeDomainError(w, r, domain.ErrNotFound)
			return
		}
		if cfg.ReturnCancellationReader == nil {
			writeDomainError(w, r, domain.ErrDependencyUnavailable)
			return
		}
		proof, err := cfg.ReturnCancellationReader.IntakeCancellation(r.Context(), id)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				writeDomainError(w, r, domain.ErrNotFound)
			} else {
				writeDomainError(w, r, domain.ErrDependencyUnavailable)
			}
			return
		}
		writeJSON(w, 200, map[string]any{"data": proof})
	}
}
