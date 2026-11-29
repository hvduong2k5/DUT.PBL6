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
	r.Post("/api/v1/internal/care/order-ownership", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		token := strings.TrimSpace(os.Getenv("ORDER_CARE_CALLER_TOKEN"))
		if len(token) < 32 || len(r.Header.Values("Authorization")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			careOwnershipError(w, 401, "UNAUTHENTICATED")
			return
		}
		var input struct {
			OrderID     string `json:"order_id"`
			PrincipalID string `json:"principal_id"`
		}
		if err := decode(w, r, &input); err != nil {
			code, status := s.ErrorCode(err)
			careOwnershipError(w, status, code)
			return
		}
		orderID, e1 := uuid.Parse(input.OrderID)
		principalID, e2 := uuid.Parse(input.PrincipalID)
		if e1 != nil || e2 != nil || orderID == uuid.Nil || principalID == uuid.Nil {
			careOwnershipError(w, 400, "INVALID_REQUEST")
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
