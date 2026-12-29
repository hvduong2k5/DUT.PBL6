package httpapi

import (
	"crypto/subtle"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"net/http"
	"strconv"
)

// Dedicated internal read; it does not trust browser/staff headers or mint holds.
func returnHoldRevision(cfg RouterConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !cfg.ReturnHoldEnabled {
			writeError(w, r, 404, "NOT_FOUND", "Resource not found", nil)
			return
		}
		if len(cfg.ReturnHoldToken) < 32 || len(r.Header.Values("X-Internal-Token")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(cfg.ReturnHoldToken)) != 1 {
			writeError(w, r, 401, "UNAUTHENTICATED", "Service credential required", nil)
			return
		}
		id, err := uuid.Parse(chi.URLParam(r, "caseID"))
		revision, e := strconv.Atoi(chi.URLParam(r, "revision"))
		if err != nil || id == uuid.Nil || e != nil || revision < 1 || revision > 2147483647 {
			writeDomainError(w, r, domain.ErrNotFound)
			return
		}
		if cfg.ReturnHoldReader == nil {
			writeDomainError(w, r, domain.ErrDependencyUnavailable)
			return
		}
		proof, err := cfg.ReturnHoldReader.HoldRevision(r.Context(), id, revision)
		if err != nil {
			if err == domain.ErrNotFound {
				writeDomainError(w, r, err)
			} else {
				writeDomainError(w, r, domain.ErrDependencyUnavailable)
			}
			return
		}
		writeJSON(w, 200, map[string]any{"data": proof})
	}
}
