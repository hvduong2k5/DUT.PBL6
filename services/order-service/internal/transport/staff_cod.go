package transport

import (
	"github.com/go-chi/chi/v5"
	"github.com/omamx/order-service/internal/app"
	"github.com/omamx/order-service/internal/persistence"
	"net/http"
	"strconv"
)

func codRoutes(s *app.Service, r chi.Router) {
	const path = "/api/v1/admin/payments/cod-settlements"
	r.Get(path, func(w http.ResponseWriter, r *http.Request) {
		actor, ok := paymentStaff(s, w, r)
		if !ok {
			return
		}
		page := 1
		if r.URL.Query().Has("page") {
			page, _ = strconv.Atoi(r.URL.Query().Get("page"))
		}
		items, more, err := s.Payment.ListCOD(r.Context(), actor, page)
		if err != nil {
			sepayError(s, w, err)
			return
		}
		write(w, 200, map[string]any{"items": items, "has_more": more})
	})
	r.Post(path, func(w http.ResponseWriter, r *http.Request) {
		actor, ok := paymentStaff(s, w, r)
		if !ok {
			return
		}
		var cmd persistence.CODCommand
		if err := paymentDecode(w, r, &cmd); err != nil {
			sepayError(s, w, err)
			return
		}
		replay, err := s.Payment.SettleCOD(r.Context(), actor, cmd, commandKey(r), s.C.Mode == "sandbox")
		if err != nil {
			sepayError(s, w, err)
			return
		}
		write(w, 200, map[string]any{"state": "CONFIRMED", "replay": replay})
	})
}
