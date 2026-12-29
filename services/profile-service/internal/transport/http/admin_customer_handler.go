package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/profile-service/internal/domain"
)

// PermissionCustomerProfileView gates the staff customer administration
// reads. The middleware only honours a GLOBAL grant for it.
const PermissionCustomerProfileView = "CUSTOMER_PROFILE_VIEW"

type adminCustomerStore interface {
	ListAdminCustomers(ctx context.Context, search, status string, limit, offset int) ([]*domain.CustomerProfile, int, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.CustomerProfile, error)
}

type AdminCustomerHandler struct {
	customers adminCustomerStore
}

func NewAdminCustomerHandler(customers adminCustomerStore) *AdminCustomerHandler {
	return &AdminCustomerHandler{customers: customers}
}

// adminCustomerResponse is the staff projection of a customer profile. Date
// of birth, avatar and preferences are deliberately not exposed here.
type adminCustomerResponse struct {
	ID          uuid.UUID `json:"id"`
	UserID      uuid.UUID `json:"user_id"`
	FullName    string    `json:"full_name"`
	PhoneNumber string    `json:"phone_number"`
	Email       string    `json:"email"`
	Gender      string    `json:"gender"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func adminCustomerFrom(profile *domain.CustomerProfile) adminCustomerResponse {
	return adminCustomerResponse{
		ID:          profile.ID,
		UserID:      profile.UserID,
		FullName:    profile.FullName,
		PhoneNumber: profile.PhoneNumber,
		Email:       profile.Email,
		Gender:      profile.Gender,
		Status:      profile.Status,
		CreatedAt:   profile.CreatedAt,
		UpdatedAt:   profile.UpdatedAt,
	}
}

var adminCustomerStatuses = map[string]bool{
	"ACTIVE":               true,
	"PENDING_VERIFICATION": true,
	"SUSPENDED":            true,
	"DELETED":              true,
}

// ListCustomers handles GET /api/v1/admin/customers?q=&status=&limit=&offset=
func (h *AdminCustomerHandler) ListCustomers(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	for key := range query {
		switch key {
		case "q", "status", "limit", "offset":
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"code": "INVALID_QUERY", "error": "unsupported query parameter: " + key})
			return
		}
		if len(query[key]) != 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"code": "INVALID_QUERY", "error": "query parameter must be sent once: " + key})
			return
		}
	}

	search := strings.TrimSpace(query.Get("q"))
	if len([]rune(search)) > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "INVALID_QUERY", "error": "q must be at most 100 characters"})
		return
	}
	status := strings.TrimSpace(query.Get("status"))
	if status != "" && !adminCustomerStatuses[status] {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "INVALID_QUERY", "error": "status is not a customer status"})
		return
	}
	limit := 50
	if raw := query.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"code": "INVALID_PAGINATION", "error": "limit must be between 1 and 100"})
			return
		}
		limit = parsed
	}
	offset := 0
	if raw := query.Get("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"code": "INVALID_PAGINATION", "error": "offset must be a non-negative integer"})
			return
		}
		offset = parsed
	}

	customers, total, err := h.customers.ListAdminCustomers(r.Context(), search, status, limit, offset)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]adminCustomerResponse, 0, len(customers))
	for _, customer := range customers {
		items = append(items, adminCustomerFrom(customer))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "limit": limit, "offset": offset, "total": total,
	})
}

// GetCustomer handles GET /api/v1/admin/customers/{id}
func (h *AdminCustomerHandler) GetCustomer(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "INVALID_CUSTOMER_ID", "error": "invalid customer id format"})
		return
	}
	customer, err := h.customers.GetByID(r.Context(), id)
	if errors.Is(err, domain.ErrCustomerNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"code": "CUSTOMER_NOT_FOUND", "error": "customer profile not found"})
		return
	}
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, adminCustomerFrom(customer))
}
