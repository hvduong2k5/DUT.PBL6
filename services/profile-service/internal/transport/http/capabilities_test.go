package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/profile-service/internal/domain"
	"github.com/omamx/profile-service/internal/infrastructure/security"
)

type capabilityCustomer struct {
	id     uuid.UUID
	role   string
	status string
}

func (c capabilityCustomer) Authenticate(context.Context, string) (security.Principal, error) {
	return security.Principal{ID: c.id.String(), Role: c.role}, nil
}

func (c capabilityCustomer) GetByUserID(_ context.Context, id uuid.UUID) (*domain.CustomerProfile, error) {
	if id != c.id {
		return nil, domain.ErrCustomerNotFound
	}
	return &domain.CustomerProfile{Status: c.status}, nil
}

func TestWalletCapabilityOnlyForActiveCustomer(t *testing.T) {
	for _, tc := range []struct {
		role, status string
		code         int
		wallet       bool
	}{
		{"CUSTOMER", "ACTIVE", 200, true}, {"CUSTOMER", "PENDING_VERIFICATION", 200, false},
		{"CUSTOMER", "SUSPENDED", 200, false}, {"EMPLOYEE", "ACTIVE", 403, false},
	} {
		t.Run(tc.role+"-"+tc.status, func(t *testing.T) {
			customer := capabilityCustomer{uuid.New(), tc.role, tc.status}
			r := NewRouter(RouterConfig{Identity: customer, CustomerResolver: customer})
			req := httptest.NewRequest(http.MethodGet, "/api/v1/customer/capabilities", nil)
			req.Header.Set("Authorization", "Bearer test")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			var body struct {
				Capabilities []string `json:"capabilities"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.code || slices.Contains(body.Capabilities, "LOYALTY_VIEW") != tc.wallet || slices.Contains(body.Capabilities, "REVIEW_CREATE") != tc.wallet {
				t.Fatal(w.Code, body)
			}
		})
	}
}
