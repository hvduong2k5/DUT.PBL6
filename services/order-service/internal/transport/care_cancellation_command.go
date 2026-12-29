package transport

import (
	"crypto/subtle"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/app"
	"github.com/omamx/order-service/internal/careprovider"
	"github.com/omamx/order-service/internal/persistence"
	"io"
	"net/http"
	"os"
	"strings"
)

func registerCareCancellationCommand(router chi.Router, s *app.Service) {
	router.Post("/api/v1/internal/orders/{orderID}/care-return-cancellations/{caseID}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if os.Getenv("ORDER_CARE_RETURN_CANCELLATIONS_ENABLED") != "true" {
			careReturnContextError(w, 404, "NOT_FOUND")
			return
		}
		token := strings.TrimSpace(os.Getenv("ORDER_CARE_CANCELLATION_COMMAND_TOKEN"))
		bad := len(token) < 32 || strings.IndexFunc(token, func(c rune) bool { return c < 33 || c > 126 }) >= 0
		for _, name := range []string{"ORDER_CARE_RETURN_TOKEN", "ORDER_CARE_CALLER_TOKEN", "ORDER_CARE_HOLD_TOKEN", "ORDER_CARE_RETURN_ADMISSION_TOKEN", "ORDER_CARE_CANCELLATION_PROOF_TOKEN"} {
			if token == strings.TrimSpace(os.Getenv(name)) {
				bad = true
			}
		}
		if bad {
			careReturnContextError(w, 503, "CARE_CANCELLATION_UNAVAILABLE")
			return
		}
		if len(r.Header.Values("X-Internal-Token")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(token)) != 1 {
			careReturnContextError(w, 401, "UNAUTHENTICATED")
			return
		}
		order, caseID := chi.URLParam(r, "orderID"), chi.URLParam(r, "caseID")
		for _, value := range []string{order, caseID} {
			id, e := uuid.Parse(value)
			if e != nil || id == uuid.Nil || id.String() != value {
				careReturnContextError(w, 400, "INVALID_REQUEST")
				return
			}
		}
		body, e := io.ReadAll(io.LimitReader(r.Body, 1))
		if e != nil || len(body) != 0 || r.URL.RawQuery != "" || len(r.Header.Values("Idempotency-Key")) != 1 || r.Header.Get("Idempotency-Key") != "intake-release:"+caseID {
			careReturnContextError(w, 400, "INVALID_REQUEST")
			return
		}
		reader, e := careprovider.NewCancellationClient(os.Getenv("ORDER_CARE_HOLD_ORIGIN"), os.Getenv("ORDER_CARE_CANCELLATION_PROOF_TOKEN"), os.Getenv("ORDER_CARE_HOLD_ALLOW_INSECURE_HTTP") == "true")
		if e != nil {
			careReturnContextError(w, 503, "CARE_CANCELLATION_UNAVAILABLE")
			return
		}
		e = s.ReconcileCareReturnCancellationForOrder(r.Context(), order, caseID, reader)
		if e != nil {
			if errors.Is(e, persistence.ErrConflict) || errors.Is(e, persistence.ErrIntegrity) || errors.Is(e, persistence.ErrScope) {
				careReturnContextError(w, 409, "CARE_CANCELLATION_CONFLICT")
			} else {
				careReturnContextError(w, 503, "CARE_CANCELLATION_UNAVAILABLE")
			}
			return
		}
		write(w, 200, map[string]any{"data": map[string]string{"contract_version": "care-return-intake-release.v1", "order_id": order, "case_id": caseID, "status": "CONFIRMED"}})
	})
}
