package returninspection

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

type ExaminationRepository interface {
	ExaminationReadContext(context.Context, string, string, string, string) (ExaminationContext, error)
	RecordExamination(context.Context, string, string, string, string, string, ExaminationCommand) (Examination, bool, error)
}

// Same pinned receiving warehouse and private listener, independent execution gate.
func ExaminationSettings(flag, warehouse, address string) (bool, error) {
	if flag != "" && flag != "true" && flag != "false" {
		return false, errors.New("INVENTORY_RETURN_EXAMINATIONS_ENABLED must be true or false")
	}
	enabled, err := GoodsSettings(flag, warehouse, address)
	if err != nil {
		return false, fmt.Errorf("return examinations require a configured warehouse UUID and private admin bind: %w", err)
	}
	return enabled, nil
}

func ExaminationHandler(store ExaminationRepository, o GoodsOptions) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", uuid.NewString())
		if !o.Enabled {
			failure(w, 404, "NOT_FOUND")
			return
		}
		if !UUID(o.WarehouseID) || o.Key == nil || o.Key.N == nil || o.Key.N.BitLen() < 2048 || o.Key.E < 3 || o.Key.E%2 == 0 || o.Issuer == "" || o.Audience == "" {
			failure(w, 503, "DEPENDENCY_UNAVAILABLE")
			return
		}
		actor, status := o.actorPermissions(r, "RETURN_GOODS_INSPECTION_VIEW", "RETURN_GOODS_INSPECT")
		if status != 0 {
			code := "FORBIDDEN"
			if status == 401 {
				code = "UNAUTHENTICATED"
				w.Header().Set("WWW-Authenticate", "Bearer")
			}
			failure(w, status, code)
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, GoodsPath), "/")
		if !strings.HasPrefix(r.URL.Path, GoodsPath) || len(parts) != 2 || !UUID(parts[0]) || parts[1] != "examination" || r.URL.EscapedPath() != r.URL.Path {
			failure(w, 404, "NOT_FOUND")
			return
		}
		if r.URL.RawQuery != "" || r.URL.ForceQuery {
			failure(w, 400, "INVALID_ARGUMENT")
			return
		}
		if r.Method != "GET" && r.Method != "POST" {
			w.Header().Set("Allow", "GET, POST")
			failure(w, 405, "METHOD_NOT_ALLOWED")
			return
		}
		fail := func(err error) {
			if errors.Is(err, ErrGoodsForbidden) {
				failure(w, 403, "FORBIDDEN")
			} else {
				handleError(w, err)
			}
		}
		trace := w.Header().Get("X-Request-Id")
		if r.Method == "GET" {
			if r.Body != nil {
				raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1))
				if err != nil || len(raw) > 0 {
					failure(w, 400, "INVALID_ARGUMENT")
					return
				}
			}
			value, err := store.ExaminationReadContext(r.Context(), parts[0], o.WarehouseID, actor, trace)
			if err != nil {
				fail(err)
				return
			}
			send(w, 200, value)
			return
		}
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
			failure(w, 415, "UNSUPPORTED_MEDIA_TYPE")
			return
		}
		key := r.Header.Get("Idempotency-Key")
		if len(r.Header.Values("Idempotency-Key")) != 1 || !Key(key) || strings.Contains(key, ",") {
			failure(w, 400, "IDEMPOTENCY_KEY_REQUIRED")
			return
		}
		ctx := r.Context()
		if values := r.Header.Values("Traceparent"); len(values) > 0 {
			if len(values) != 1 {
				failure(w, 400, "INVALID_ARGUMENT")
				return
			}
			ctx, err = WithExaminationTraceparent(ctx, values[0])
			if err != nil {
				failure(w, 400, "INVALID_ARGUMENT")
				return
			}
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
		if err != nil {
			var large *http.MaxBytesError
			if errors.As(err, &large) {
				failure(w, 413, "REQUEST_TOO_LARGE")
			} else {
				failure(w, 400, "INVALID_ARGUMENT")
			}
			return
		}
		command, err := decodeExamination(raw)
		if err != nil {
			failure(w, 400, "INVALID_ARGUMENT")
			return
		}
		value, created, err := store.RecordExamination(ctx, parts[0], o.WarehouseID, actor, key, trace, command)
		if err != nil {
			fail(err)
			return
		}
		status = 200
		if created {
			status = 201
		}
		send(w, status, value)
	})
}
