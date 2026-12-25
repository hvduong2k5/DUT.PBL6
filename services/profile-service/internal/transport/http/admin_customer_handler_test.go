package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/profile-service/internal/domain"
)

type fakeAdminCustomerStore struct {
	customers []*domain.CustomerProfile
	search    string
	status    string
	limit     int
	offset    int
}

func (f *fakeAdminCustomerStore) ListAdminCustomers(_ context.Context, search, status string, limit, offset int) ([]*domain.CustomerProfile, int, error) {
	f.search, f.status, f.limit, f.offset = search, status, limit, offset
	return f.customers, len(f.customers), nil
}

func (f *fakeAdminCustomerStore) GetByID(_ context.Context, id uuid.UUID) (*domain.CustomerProfile, error) {
	for _, customer := range f.customers {
		if customer.ID == id {
			return customer, nil
		}
	}
	return nil, domain.ErrCustomerNotFound
}

func adminCustomerFixture() *domain.CustomerProfile {
	dob := time.Date(1990, 1, 2, 0, 0, 0, 0, time.UTC)
	return &domain.CustomerProfile{
		ID: uuid.New(), UserID: uuid.New(), FullName: "Nguyen Van A",
		PhoneNumber: "0905000000", Email: "a@example.test", DateOfBirth: &dob,
		Gender: "MALE", Status: "ACTIVE",
		Preferences: map[string]any{"allergy_alert": []any{"PEANUT"}},
		CreatedAt:   time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		UpdatedAt:   time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
	}
}

func TestListAdminCustomersProjectsAndPaginates(t *testing.T) {
	store := &fakeAdminCustomerStore{customers: []*domain.CustomerProfile{adminCustomerFixture()}}
	handler := NewAdminCustomerHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/customers?q=Nguyen&status=ACTIVE&limit=25&offset=50", nil)
	w := httptest.NewRecorder()
	handler.ListCustomers(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if store.search != "Nguyen" || store.status != "ACTIVE" || store.limit != 25 || store.offset != 50 {
		t.Fatalf("store args = %q %q %d %d", store.search, store.status, store.limit, store.offset)
	}
	body := w.Body.String()
	for _, leaked := range []string{"date_of_birth", "preferences", "PEANUT", "avatar_url"} {
		if strings.Contains(body, leaked) {
			t.Fatalf("response leaks %q: %s", leaked, body)
		}
	}
	var decoded struct {
		Items []adminCustomerResponse `json:"items"`
		Total int                     `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Total != 1 || len(decoded.Items) != 1 || decoded.Items[0].FullName != "Nguyen Van A" {
		t.Fatalf("decoded = %+v", decoded)
	}
}

func TestListAdminCustomersRejectsInvalidQuery(t *testing.T) {
	handler := NewAdminCustomerHandler(&fakeAdminCustomerStore{})
	for _, target := range []string{
		"/api/v1/admin/customers?status=UNKNOWN",
		"/api/v1/admin/customers?limit=0",
		"/api/v1/admin/customers?limit=101",
		"/api/v1/admin/customers?offset=-1",
		"/api/v1/admin/customers?unknown=1",
		"/api/v1/admin/customers?limit=10&limit=20",
	} {
		w := httptest.NewRecorder()
		handler.ListCustomers(w, httptest.NewRequest(http.MethodGet, target, nil))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, body = %s", target, w.Code, w.Body.String())
		}
	}
}

func TestGetAdminCustomer(t *testing.T) {
	customer := adminCustomerFixture()
	handler := NewAdminCustomerHandler(&fakeAdminCustomerStore{customers: []*domain.CustomerProfile{customer}})
	router := chi.NewRouter()
	router.Get("/api/v1/admin/customers/{id}", handler.GetCustomer)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/customers/"+customer.ID.String(), nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), customer.ID.String()) {
		t.Fatalf("detail status = %d, body = %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/customers/"+uuid.NewString(), nil))
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "CUSTOMER_NOT_FOUND") {
		t.Fatalf("missing status = %d, body = %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/customers/not-a-uuid", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d, body = %s", w.Code, w.Body.String())
	}
}
