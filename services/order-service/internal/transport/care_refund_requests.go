package transport

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/order-service/internal/app"
	"github.com/omamx/order-service/internal/persistence"
)

// registerCareRefundRequests exposes Care's refund-request intake. It is a
// dedicated writer/reader credential, separate from the other Care tokens, and
// default off. It never moves money: FINANCE turns a request into an approval.
func registerCareRefundRequests(router chi.Router, service *app.Service) {
	authorize := func(w http.ResponseWriter, r *http.Request) bool {
		w.Header().Set("Cache-Control", "no-store")
		if os.Getenv("ORDER_CARE_REFUND_REQUESTS_ENABLED") != "true" {
			careReturnContextError(w, 404, "NOT_FOUND")
			return false
		}
		token := strings.TrimSpace(os.Getenv("ORDER_CARE_REFUND_TOKEN"))
		for _, other := range []string{"ORDER_CARE_RETURN_TOKEN", "ORDER_CARE_RETURN_ADMISSION_TOKEN", "ORDER_CARE_CALLER_TOKEN", "ORDER_CARE_HOLD_TOKEN"} {
			if token == strings.TrimSpace(os.Getenv(other)) {
				token = ""
			}
		}
		if len(token) < 32 {
			careReturnContextError(w, 503, "CARE_REFUND_REQUESTS_UNAVAILABLE")
			return false
		}
		if len(r.Header.Values("X-Internal-Token")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(token)) != 1 {
			careReturnContextError(w, 401, "UNAUTHENTICATED")
			return false
		}
		return true
	}
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			careReturnContextError(w, 404, "NOT_FOUND")
		case errors.Is(err, persistence.ErrInput):
			careReturnContextError(w, 400, "INVALID_REQUEST")
		case errors.Is(err, persistence.ErrConflict):
			careReturnContextError(w, 409, "CARE_REFUND_REQUEST_CONFLICT")
		default:
			careReturnContextError(w, 503, "CARE_REFUND_REQUESTS_UNAVAILABLE")
		}
	}
	router.Post("/api/v1/internal/care/refund-requests", func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r) {
			return
		}
		contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || contentType != "application/json" || r.URL.RawQuery != "" || len(r.Header.Values("Idempotency-Key")) != 1 {
			careReturnContextError(w, 400, "INVALID_REQUEST")
			return
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		var in persistence.CareRefundRequestInput
		var extra any
		if decoder.Decode(&in) != nil || decoder.Decode(&extra) != io.EOF {
			careReturnContextError(w, 400, "INVALID_REQUEST")
			return
		}
		// The key must be the Care obligation id so a retry can never address another request.
		if r.Header.Get("Idempotency-Key") != in.RequestID {
			careReturnContextError(w, 400, "INVALID_REQUEST")
			return
		}
		if service.Payment == nil {
			careReturnContextError(w, 503, "CARE_REFUND_REQUESTS_UNAVAILABLE")
			return
		}
		view, created, err := service.Payment.CreateCareRefundRequest(r.Context(), in)
		if err != nil {
			fail(w, err)
			return
		}
		status := 200
		if created {
			status = 201
		}
		write(w, status, map[string]any{"data": view})
	})
	router.Get("/api/v1/internal/care/refund-requests/{requestID}", func(w http.ResponseWriter, r *http.Request) {
		if !authorize(w, r) {
			return
		}
		id, err := uuid.Parse(chi.URLParam(r, "requestID"))
		if err != nil || id == uuid.Nil {
			careReturnContextError(w, 404, "NOT_FOUND")
			return
		}
		if service.Payment == nil {
			careReturnContextError(w, 503, "CARE_REFUND_REQUESTS_UNAVAILABLE")
			return
		}
		view, err := service.Payment.CareRefundRequest(r.Context(), id.String())
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, map[string]any{"data": view})
	})
}
