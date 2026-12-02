package transport

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/omamx/order-service/internal/app"
)

func registerCareAdmissions(router chi.Router, service *app.Service) {
	router.Post("/api/v1/internal/orders/{orderID}/care-return-admissions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if os.Getenv("ORDER_CARE_RETURN_ADMISSIONS_ENABLED") != "true" {
			careReturnContextError(w, 404, "NOT_FOUND")
			return
		}
		token := strings.TrimSpace(os.Getenv("ORDER_CARE_RETURN_ADMISSION_TOKEN"))
		if len(token) < 32 || token == strings.TrimSpace(os.Getenv("ORDER_CARE_RETURN_TOKEN")) || token == strings.TrimSpace(os.Getenv("ORDER_CARE_CALLER_TOKEN")) || token == strings.TrimSpace(os.Getenv("ORDER_CARE_HOLD_TOKEN")) {
			careReturnContextError(w, 503, "CARE_ADMISSION_UNAVAILABLE")
			return
		}
		if len(r.Header.Values("X-Internal-Token")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Internal-Token")), []byte(token)) != 1 {
			careReturnContextError(w, 401, "UNAUTHENTICATED")
			return
		}
		contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || contentType != "application/json" || r.URL.RawQuery != "" || len(r.Header.Values("Idempotency-Key")) != 1 {
			careReturnContextError(w, 400, "INVALID_REQUEST")
			return
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		first, err := decoder.Token()
		if err != nil || first != json.Delim('{') {
			careReturnContextError(w, 400, "INVALID_REQUEST")
			return
		}
		fields := map[string]string{}
		for decoder.More() {
			token, err := decoder.Token()
			name, ok := token.(string)
			if err != nil || !ok || (name != "case_id" && name != "customer_id" && name != "request_hash") {
				careReturnContextError(w, 400, "INVALID_REQUEST")
				return
			}
			if _, exists := fields[name]; exists {
				careReturnContextError(w, 400, "INVALID_REQUEST")
				return
			}
			var value string
			if decoder.Decode(&value) != nil {
				careReturnContextError(w, 400, "INVALID_REQUEST")
				return
			}
			fields[name] = value
		}
		end, err := decoder.Token()
		var extra any
		if err != nil || end != json.Delim('}') || len(fields) != 3 || decoder.Decode(&extra) != io.EOF {
			careReturnContextError(w, 400, "INVALID_REQUEST")
			return
		}
		result, err := service.AdmitCareReturn(r.Context(), chi.URLParam(r, "orderID"), app.CareReturnAdmissionInput{CaseID: fields["case_id"], CustomerID: fields["customer_id"], RequestHash: fields["request_hash"]}, r.Header.Get("Idempotency-Key"), os.Getenv("ORDER_CARE_RETURN_WAREHOUSES_JSON"))
		if err != nil {
			code, status := service.ErrorCode(err)
			careReturnContextError(w, status, code)
			return
		}
		write(w, 200, map[string]any{"data": result})
	})
}
