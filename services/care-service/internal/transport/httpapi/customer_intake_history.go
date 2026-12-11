package httpapi

import (
	"io"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

func customerIntakeHistory(cfg RouterConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		actor, ok := AuthenticatedActor(r.Context())
		if !ok {
			writeError(w, r, 401, "UNAUTHENTICATED", "Authentication is required", nil)
			return
		}
		order := chi.URLParam(r, "orderID")
		id, err := uuid.Parse(order)
		if err != nil || id == uuid.Nil || id.String() != order {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
		if len(r.URL.RawQuery) > 128 {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
		var after uuid.UUID
		for key, values := range query {
			if key != "after_intake_id" || len(values) != 1 {
				writeDomainError(w, r, domain.ErrInvalidArgument)
				return
			}
			after, err = uuid.Parse(values[0])
			if err != nil || after == uuid.Nil || after.String() != values[0] {
				writeDomainError(w, r, domain.ErrInvalidArgument)
				return
			}
		}
		if r.ContentLength > 0 || len(r.TransferEncoding) > 0 {
			writeDomainError(w, r, domain.ErrInvalidArgument)
			return
		}
		if r.Body != nil {
			body, err := io.ReadAll(io.LimitReader(r.Body, 1))
			if err != nil || len(body) != 0 {
				writeDomainError(w, r, domain.ErrInvalidArgument)
				return
			}
		}
		if cfg.CustomerIntakeHistoryReader == nil {
			writeDomainError(w, r, domain.ErrDependencyUnavailable)
			return
		}
		value, err := cfg.CustomerIntakeHistoryReader.CustomerIntakeHistory(r.Context(), actor.ID, order, after)
		if err != nil {
			writeDomainError(w, r, domain.ErrDependencyUnavailable)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": value})
	}
}
