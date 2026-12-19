package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

const MediaCompletionRequestBudget = 125 * time.Second
const MediaCompletionWriteBudget = 130 * time.Second

func mediaCompletionRequest(r *http.Request) bool {
	const prefix = "/api/v1/media/upload-sessions/"
	if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, prefix) || r.URL.Path != r.URL.EscapedPath() || r.URL.RawQuery != "" || r.URL.ForceQuery {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix), "/")
	if len(parts) != 2 || parts[1] != "complete" {
		return false
	}
	id, err := uuid.Parse(parts[0])
	return err == nil && id != uuid.Nil && id.String() == parts[0]
}

// Only verified route shape selects the copy/scan budget. Authentication, rate
// limiting, upload TTL and the operation's own 120s cap remain authoritative.
func RequestBudgets(next http.Handler) http.Handler {
	ordinary := chimiddleware.Timeout(15 * time.Second)(next)
	complete := chimiddleware.Timeout(MediaCompletionRequestBudget)(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !mediaCompletionRequest(r) {
			ordinary.ServeHTTP(w, r)
			return
		}
		err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(MediaCompletionWriteBudget))
		// In-memory test recorders have no socket deadline. Actual net/http
		// listeners support this; a failed socket deadline never starts scanning.
		if err != nil && !errors.Is(err, http.ErrNotSupported) {
			writeError(w, r, 503, "DEPENDENCY_UNAVAILABLE", "Completion transport is unavailable", nil)
			return
		}
		complete.ServeHTTP(w, r)
	})
}
