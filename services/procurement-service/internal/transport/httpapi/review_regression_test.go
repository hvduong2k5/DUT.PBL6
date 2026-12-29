package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/procurement-service/internal/application"
	"github.com/omamx/procurement-service/internal/transport/httpapi"
)

func TestIdentityScopeGrantsDoNotInvalidateOrBroadenProcurementAccess(t *testing.T) {
	handler, err := httpapi.NewRouter(application.NewService(&readContractRepository{httpRepository: newHTTPRepository()}), testIdentityConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		grants []string
		status int
	}{
		{[]string{"PROCUREMENT_VIEW#GLOBAL"}, 200},
		{[]string{"PROCUREMENT_VIEW#GLOBAL", "ORDER_VIEW#BRANCH#BR-01"}, 200},
		{[]string{"PROCUREMENT_VIEW#GLOBAL", "ORDER_VIEW#CHANNEL#D2C"}, 200},
		{[]string{"PROCUREMENT_VIEW#GLOBAL", "ORDER_VIEW#WAREHOUSE#WH-02", "ORDER_VIEW#BRANCH#BR-01", "ORDER_VIEW#CHANNEL#B2B"}, 200},
		{[]string{"ORDER_VIEW#BRANCH#BR-01", "ORDER_VIEW#CHANNEL#D2C"}, 403},
		{[]string{"PROCUREMENT_VIEW#BRANCH#BR-01"}, 403},
		{[]string{"PROCUREMENT_VIEW#CHANNEL#D2C"}, 403},
		{[]string{"PROCUREMENT_VIEW#WAREHOUSE#WH-01", "ORDER_VIEW#BRANCH#BR-01"}, 403},
	}
	for _, bad := range []string{"ORDER_VIEW#BRANCH", "ORDER_VIEW#CHANNEL#", "ORDER_VIEW#BRANCH# BR-01", "ORDER_VIEW#GLOBAL#BR-01", "ORDER_VIEW#UNKNOWN#X", "ORDER_VIEW#CHANNEL#D2C#EXTRA"} {
		tests = append(tests, struct {
			grants []string
			status int
		}{[]string{"PROCUREMENT_VIEW#GLOBAL", bad}, 401})
	}
	for _, test := range tests {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/admin/procurement/materials", nil)
		request.Header.Set("Authorization", "Bearer "+employeeTokenWithGrants("scope-regression", test.grants))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.status {
			t.Fatalf("grants=%v status=%d want=%d: %s", test.grants, response.Code, test.status, response.Body.String())
		}
	}
}

func TestMaterialCreateRejectsUnreceivableIdentifiersBeforePersistence(t *testing.T) {
	repo := newHTTPRepository()
	handler := newHandler(repo)
	for _, test := range []struct {
		code, unit string
		status     int
	}{
		{strings.Repeat("A", 50), "KG", 201},
		{"GRAM-MATERIAL", "gRaM", 201},
		{strings.Repeat("B", 51), "KG", 400},
		{strings.Repeat("C", 80), "KG", 400},
		{strings.Repeat("Ế", 17), "KG", 400},
		{"LITER-MATERIAL", "L", 400},
		{"BOX-MATERIAL", "BOX", 400},
	} {
		body, _ := json.Marshal(map[string]string{"code": test.code, "name": "Receiving material", "base_unit": test.unit})
		response := performRequestWithIdempotency(handler, "POST", "/api/v1/admin/procurement/materials", string(body), "material-regression", "PO_EDITOR", uuid.NewString())
		if response.Code != test.status {
			t.Fatalf("code bytes=%d unit=%s got=%d want=%d: %s", len(test.code), test.unit, response.Code, test.status, response.Body.String())
		}
	}
	if len(repo.materials) != 2 {
		t.Fatalf("invalid master data persisted: %d materials", len(repo.materials))
	}
}
