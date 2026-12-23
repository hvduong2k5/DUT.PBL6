package transport

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/app"
)

func registerCareOwnership(r chi.Router, s *app.Service) {
	registerCareAdmissions(r, s)
	registerCareRefundRequests(r, s)
	registerCareCancellationCommand(r, s)
	r.Get("/api/v1/internal/orders/{orderID}/care-return-context", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if os.Getenv("ORDER_CARE_RETURN_CONTEXT_ENABLED") != "true" {
			careReturnContextError(w, 404, "NOT_FOUND")
			return
		}
		token := strings.TrimSpace(os.Getenv("ORDER_CARE_RETURN_TOKEN"))
		if len(token) < 32 || len(r.Header.Values("X-Internal-Token")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(token)) != 1 {
			careReturnContextError(w, 401, "UNAUTHENTICATED")
			return
		}
		id, err := uuid.Parse(chi.URLParam(r, "orderID"))
		if err != nil || id == uuid.Nil {
			careReturnContextError(w, 404, "NOT_FOUND")
			return
		}
		out, err := s.CareReturnContext(r.Context(), id.String(), os.Getenv("ORDER_CARE_RETURN_WAREHOUSES_JSON"))
		if err != nil {
			code, status := s.ErrorCode(err)
			careReturnContextError(w, status, code)
			return
		}
		write(w, 200, map[string]any{"data": out})
	})
	r.Post("/api/v1/internal/care/review-lines", func(w http.ResponseWriter, r *http.Request) {
		orderID, principalID, ok := carePurchaseRequest(w, r, s)
		if !ok {
			return
		}
		lines, err := s.CareReviewLines(r.Context(), orderID, principalID)
		if err != nil {
			careOwnershipError(w, 503, "REVIEW_PROOF_UNAVAILABLE")
			return
		}
		write(w, 200, map[string]any{"lines": lines})
	})
	r.Post("/api/v1/internal/care/order-ownership", func(w http.ResponseWriter, r *http.Request) {
		orderID, principalID, ok := carePurchaseRequest(w, r, s)
		if !ok {
			return
		}
		var owned bool
		err := s.DB.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM orders WHERE id=$1 AND principal_id=$2 AND scope=$3)`, orderID.String(), principalID.String(), "customer:"+principalID.String()).Scan(&owned)
		if err != nil {
			careOwnershipError(w, 503, "ORDER_OWNERSHIP_UNAVAILABLE")
			return
		}
		write(w, 200, map[string]bool{"owned": owned})
	})
}

func careOwnershipError(w http.ResponseWriter, status int, code string) {
	write(w, status, map[string]any{"code": code, "message": "Unable to verify order ownership.", "requestId": uuid.NewString(), "errors": []any{}})
}

func careReturnContextError(w http.ResponseWriter, status int, code string) {
	write(w, status, map[string]any{"code": code, "message": "Unable to obtain return eligibility context.", "requestId": uuid.NewString(), "errors": []any{}})
}

func carePurchaseRequest(w http.ResponseWriter, r *http.Request, s *app.Service) (uuid.UUID, uuid.UUID, bool) {
	w.Header().Set("Cache-Control", "no-store")
	token := strings.TrimSpace(os.Getenv("ORDER_CARE_CALLER_TOKEN"))
	if len(token) < 32 || len(r.Header.Values("Authorization")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
		careOwnershipError(w, 401, "UNAUTHENTICATED")
		return uuid.Nil, uuid.Nil, false
	}
	var input struct {
		OrderID     string `json:"order_id"`
		PrincipalID string `json:"principal_id"`
	}
	if err := decode(w, r, &input); err != nil {
		code, status := s.ErrorCode(err)
		careOwnershipError(w, status, code)
		return uuid.Nil, uuid.Nil, false
	}
	orderID, e1 := uuid.Parse(input.OrderID)
	principalID, e2 := uuid.Parse(input.PrincipalID)
	if e1 != nil || e2 != nil || orderID == uuid.Nil || principalID == uuid.Nil {
		careOwnershipError(w, 400, "INVALID_REQUEST")
		return uuid.Nil, uuid.Nil, false
	}
	return orderID, principalID, true
}
