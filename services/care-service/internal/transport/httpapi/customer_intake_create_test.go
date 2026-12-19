package httpapi

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const validIntakeBody = `{"order_id":"11111111-1111-4111-8111-111111111111","requested_resolution":"RETURN_AND_REFUND","reason_code":"DAMAGED","customer_note":"","lines":[{"order_line_id":"line-1","quantity":1}],"evidence_file_ids":[]}`

func TestCustomerIntakeParserClosedCommand(t *testing.T) {
	_, err := parseCustomerIntake([]byte(validIntakeBody))
	require.NoError(t, err)
	_, err = parseCustomerIntake([]byte(strings.Replace(validIntakeBody, `"quantity":1`, `"quantity":2147483647`, 1)))
	require.NoError(t, err)
	for name, body := range map[string]string{
		"duplicate":           strings.Replace(validIntakeBody, `"customer_note":""`, `"customer_note":"","customer_note":""`, 1),
		"escaped duplicate":   strings.Replace(validIntakeBody, `"customer_note":""`, `"customer_note":"","customer_n\u006fte":""`, 1),
		"nested duplicate":    strings.Replace(validIntakeBody, `"quantity":1`, `"quantity":1,"quantity":1`, 1),
		"unknown":             strings.Replace(validIntakeBody, `"customer_note":""`, `"customer_note":"","customer_id":"forged"`, 1),
		"nested unknown":      strings.Replace(validIntakeBody, `"quantity":1`, `"quantity":1,"amount":1`, 1),
		"wrong nested casing": strings.Replace(validIntakeBody, `"quantity":1`, `"Quantity":1`, 1),
		"missing":             strings.Replace(validIntakeBody, `"customer_note":"",`, "", 1),
		"null note":           strings.Replace(validIntakeBody, `"customer_note":""`, `"customer_note":null`, 1),
		"null files":          strings.Replace(validIntakeBody, `"evidence_file_ids":[]`, `"evidence_file_ids":null`, 1),
		"nil order":           strings.ReplaceAll(validIntakeBody, "11111111-1111-4111-8111-111111111111", uuid.Nil.String()),
		"urn order":           strings.ReplaceAll(validIntakeBody, "11111111-1111-4111-8111-111111111111", "urn:uuid:11111111-1111-4111-8111-111111111111"),
		"bad resolution":      strings.Replace(validIntakeBody, "RETURN_AND_REFUND", "REFUND_ONLY", 1),
		"zero":                strings.Replace(validIntakeBody, `"quantity":1`, `"quantity":0`, 1),
		"overflow":            strings.Replace(validIntakeBody, `"quantity":1`, `"quantity":2147483648`, 1),
		"fraction":            strings.Replace(validIntakeBody, `"quantity":1`, `"quantity":1.0`, 1),
		"null quantity":       strings.Replace(validIntakeBody, `"quantity":1`, `"quantity":null`, 1),
		"duplicate lines":     strings.Replace(validIntakeBody, `{"order_line_id":"line-1","quantity":1}`, `{"order_line_id":"line-1","quantity":1},{"order_line_id":"line-1","quantity":1}`, 1),
		"duplicate files":     strings.Replace(validIntakeBody, `"evidence_file_ids":[]`, `"evidence_file_ids":["11111111-1111-4111-8111-111111111111","11111111-1111-4111-8111-111111111111"]`, 1),
		"nil file":            strings.Replace(validIntakeBody, `"evidence_file_ids":[]`, `"evidence_file_ids":["00000000-0000-0000-0000-000000000000"]`, 1),
		"trailing":            validIntakeBody + `{}`,
		"invalid utf8":        strings.Replace(validIntakeBody, "DAMAGED", string([]byte{255}), 1),
		"note bytes":          strings.Replace(validIntakeBody, `"customer_note":""`, `"customer_note":"`+strings.Repeat("ế", 668)+`"`, 1),
		"blank reason":        strings.Replace(validIntakeBody, "DAMAGED", " ", 1),
		"nul reason":          strings.Replace(validIntakeBody, "DAMAGED", `D\u0000`, 1),
		"empty lines":         strings.Replace(validIntakeBody, `[{"order_line_id":"line-1","quantity":1}]`, `[]`, 1),
		"scalar":              `true`,
	} {
		t.Run(name, func(t *testing.T) { _, err := parseCustomerIntake([]byte(body)); require.Error(t, err) })
	}
}

func TestCustomerIntakeIngressRejectsBeforeCallingService(t *testing.T) {
	for _, tc := range []struct {
		name, body, key, media, target string
		status                         int
	}{
		{"missing key", validIntakeBody, "", "application/json", "/", 400},
		{"short key", validIntakeBody, "short", "application/json", "/", 400},
		{"whitespace key", validIntakeBody, "original key 123456", "application/json", "/", 400},
		{"query", validIntakeBody, "original-key-123456", "application/json", "/?x=1", 400},
		{"empty query", validIntakeBody, "original-key-123456", "application/json", "/?", 400},
		{"media", validIntakeBody, "original-key-123456", "text/plain", "/", 415},
		{"malformed media", validIntakeBody, "original-key-123456", "application/json; broken", "/", 415},
		{"body", `{}`, "original-key-123456", "application/json", "/", 400},
		{"oversized", strings.Repeat(" ", customerIntakeBodyLimit+1), "original-key-123456", "application/json", "/", 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", tc.target, strings.NewReader(tc.body))
			req.Header.Set("Idempotency-Key", tc.key)
			req.Header.Set("Content-Type", tc.media)
			req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, Actor{ID: uuid.New()}))
			out := httptest.NewRecorder()
			NewReturnHandler(nil).CreateAdmitted(out, req)
			require.Equal(t, tc.status, out.Code, out.Body.String())
			require.Equal(t, "no-store", out.Header().Get("Cache-Control"))
		})
	}
	req := httptest.NewRequest("POST", "/", strings.NewReader(validIntakeBody))
	out := httptest.NewRecorder()
	NewReturnHandler(nil).CreateAdmitted(out, req)
	require.Equal(t, 401, out.Code)
	req = req.WithContext(context.WithValue(req.Context(), actorContextKey{}, Actor{ID: uuid.New()}))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Add("Idempotency-Key", "original-key-123456")
	req.Header.Add("Idempotency-Key", "other-key-12345678")
	out = httptest.NewRecorder()
	NewReturnHandler(nil).CreateAdmitted(out, req)
	require.Equal(t, 400, out.Code)
}
