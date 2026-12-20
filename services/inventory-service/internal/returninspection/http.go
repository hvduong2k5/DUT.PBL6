package returninspection

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"io"
	"mime"
	"net/http"
	"strings"
)

const Path = "/api/v1/internal/return-inspection-requests"

type Repository interface {
	Register(context.Context, Request, string) (Receipt, bool, error)
	Read(context.Context, string, string) (Receipt, error)
}

func Handler(store Repository, token string) http.Handler {
	return HandlerWithCustody(store, token, false)
}

// The peer has read-only custody access; warehouse writes remain on staff JWT routes.
func HandlerWithCustody(store Repository, token string, custodyEnabled bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+Path+"/{caseID}/{decisionID}/custody", func(w http.ResponseWriter, r *http.Request) {
		reader, ok := store.(interface {
			ReadCustody(context.Context, string, string) (Custody, error)
		})
		if !ok {
			failure(w, 503, "DEPENDENCY_UNAVAILABLE")
			return
		}
		if r.ContentLength > 0 || len(r.TransferEncoding) > 0 {
			failure(w, 400, "INVALID_ARGUMENT")
			return
		}
		out, e := reader.ReadCustody(r.Context(), r.PathValue("caseID"), r.PathValue("decisionID"))
		if e != nil {
			handleError(w, e)
			return
		}
		send(w, 200, out)
	})
	mux.HandleFunc("POST "+Path, func(w http.ResponseWriter, r *http.Request) {
		fail := func(status int, code string) { failure(w, status, code) }
		media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if e != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
			fail(415, "UNSUPPORTED_MEDIA_TYPE")
			return
		}
		if len(r.Header.Values("Idempotency-Key")) != 1 || !Key(r.Header.Get("Idempotency-Key")) {
			fail(400, "IDEMPOTENCY_KEY_REQUIRED")
			return
		}
		raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
		if e != nil {
			var large *http.MaxBytesError
			if errors.As(e, &large) {
				fail(413, "REQUEST_TOO_LARGE")
			} else {
				fail(400, "INVALID_ARGUMENT")
			}
			return
		}
		input, e := Decode(raw)
		if e != nil {
			fail(400, "INVALID_ARGUMENT")
			return
		}
		out, created, e := store.Register(r.Context(), input, r.Header.Get("Idempotency-Key"))
		if e != nil {
			handleError(w, e)
			return
		}
		status := 200
		if created {
			status = 201
		}
		send(w, status, out)
	})
	mux.HandleFunc("GET "+Path+"/{caseID}/{decisionID}", func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > 0 || len(r.TransferEncoding) > 0 {
			failure(w, 400, "INVALID_ARGUMENT")
			return
		}
		out, e := store.Read(r.Context(), r.PathValue("caseID"), r.PathValue("decisionID"))
		if e != nil {
			handleError(w, e)
			return
		}
		send(w, 200, out)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", uuid.NewString())
		if len(token) < 32 || len(r.Header.Values("Authorization")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			failure(w, 401, "UNAUTHENTICATED")
			return
		}
		if r.URL.RawQuery != "" || r.URL.ForceQuery {
			failure(w, 400, "INVALID_ARGUMENT")
			return
		}
		if r.URL.Path != Path && !strings.HasPrefix(r.URL.Path, Path+"/") {
			failure(w, 404, "NOT_FOUND")
			return
		}
		if r.URL.Path == Path {
			if r.Method != "POST" {
				w.Header().Set("Allow", "POST")
				failure(w, 405, "METHOD_NOT_ALLOWED")
				return
			}
		} else {
			parts := strings.Split(strings.TrimPrefix(r.URL.Path, Path+"/"), "/")
			custody := len(parts) == 3 && parts[2] == "custody"
			if (len(parts) != 2 && !custody) || !UUID(parts[0]) || !UUID(parts[1]) || (custody && (!custodyEnabled || r.URL.EscapedPath() != r.URL.Path)) {
				failure(w, 404, "NOT_FOUND")
				return
			}
			if r.Method != "GET" {
				w.Header().Set("Allow", "GET")
				failure(w, 405, "METHOD_NOT_ALLOWED")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
func send(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": value})
}
func failure(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "message": http.StatusText(status), "requestId": w.Header().Get("X-Request-Id"), "errors": []any{}})
}
func handleError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, ErrNotFound):
		failure(w, 404, "NOT_FOUND")
	case errors.Is(e, ErrConflict):
		failure(w, 409, "IDEMPOTENCY_CONFLICT")
	case errors.Is(e, ErrInvalid):
		failure(w, 400, "INVALID_ARGUMENT")
	default:
		failure(w, 503, "DEPENDENCY_UNAVAILABLE")
	}
}
