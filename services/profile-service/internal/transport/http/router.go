package http

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/profile-service/internal/domain"
	"github.com/omamx/profile-service/internal/transport/http/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

type RouterConfig struct {
	ProfileHandler       *ProfileHandler
	AddressHandler       *AddressHandler
	EmployeeHandler      *EmployeeHandler
	AdminCustomerHandler *AdminCustomerHandler
	ClaimHandler         *ClaimHandler
	IdentityToken        string
	Identity             middleware.BearerIdentity
	CustomerResolver     middleware.CustomerResolver
	Pool                 *pgxpool.Pool
	RedisClient          *redis.Client
}

func NewRouter(cfg RouterConfig) http.Handler {
	r := chi.NewRouter()

	// Global Middlewares
	r.Use(chiMiddleware.RealIP)
	r.Use(chiMiddleware.Timeout(10 * time.Second))
	r.Use(middleware.RequestLogger)
	r.Use(chiMiddleware.Recoverer)
	r.Use(middleware.PrometheusMiddleware)

	// CORS Config
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "X-Request-ID", "X-User-ID", "X-User-Role", "X-Internal-Token", "If-Match"},
		ExposedHeaders:   []string{"Link", "X-Request-ID", "ETag"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// Operational & Observability Endpoints
	r.Get("/metrics", promhttp.Handler().ServeHTTP)
	r.Get("/healthz", healthCheck(cfg.Pool, cfg.RedisClient))
	r.HandleFunc("/livez", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status": "alive"}`))
	})
	r.Get("/readyz", readinessCheck(cfg.Pool, cfg.RedisClient))

	// Public reference data: the checkout locations catalogue (provinces and
	// wards from administrative_units) contains no personal data and is
	// needed before sign-in — guest checkout and mobile pre-login address
	// forms. It is registered outside the identity middleware on purpose;
	// every other /api/v1 route stays authenticated.
	r.Get("/api/v1/locations/checkout", locationsHandler(cfg.Pool))

	// API Routes
	r.Route("/api/v1", func(api chi.Router) {
		api.Use(middleware.AuthContextWithIdentity(cfg.IdentityToken, cfg.Identity))
		api.Get("/customer/capabilities", func(w http.ResponseWriter, r *http.Request) {
			if role, _ := r.Context().Value(middleware.UserRoleKey).(string); role != "CUSTOMER" {
				writeJSON(w, 403, map[string]string{"code": "CUSTOMER_REQUIRED"})
				return
			}
			uid, ok := middleware.GetUserIDFromContext(r.Context())
			if !ok || cfg.CustomerResolver == nil {
				writeJSON(w, 401, map[string]string{"code": "AUTH_REQUIRED"})
				return
			}
			profile, err := cfg.CustomerResolver.GetByUserID(r.Context(), uid)
			if err == domain.ErrCustomerNotFound {
				writeJSON(w, 403, map[string]string{"code": "CUSTOMER_MAPPING_REQUIRED"})
				return
			}
			if err != nil || profile == nil {
				writeJSON(w, 503, map[string]string{"code": "CAPABILITY_UNAVAILABLE"})
				return
			}
			caps := []string{}
			if profile.Status == "PENDING_VERIFICATION" {
				caps = []string{"PROFILE_MANAGE"}
			}
			if profile.Status == "ACTIVE" {
				caps = []string{"CATALOG_VIEW", "CART_MANAGE", "CHECKOUT_CREATE", "PROFILE_MANAGE", "ADDRESS_MANAGE", "ORDER_HISTORY_VIEW", "SUPPORT_CREATE", "LOYALTY_VIEW"}
			}
			writeJSON(w, 200, map[string]any{"actor": "REGISTERED", "version": 1, "capabilities": caps})
		})

		// Profile Routes
		api.Route("/profile", func(p chi.Router) {
			p.Use(middleware.ResolveCustomer(cfg.CustomerResolver))
			p.Get("/", cfg.ProfileHandler.GetProfile)
			p.Put("/", cfg.ProfileHandler.UpdateProfile)

			// Addresses Sub-routes
			p.Route("/addresses", func(a chi.Router) {
				a.Get("/", cfg.AddressHandler.ListAddresses)
				a.Post("/", cfg.AddressHandler.CreateAddress)
				a.Post("/validate", cfg.AddressHandler.ValidateAddress)
				a.Post("/validate-consistency", cfg.AddressHandler.ValidateConsistency)
				a.Get("/{id}", cfg.AddressHandler.GetAddress)

				a.Put("/{id}", cfg.AddressHandler.UpdateAddress)
				a.Put("/{id}/default", cfg.AddressHandler.SwitchDefaultAddress)
				a.Patch("/{id}/default", cfg.AddressHandler.SwitchDefaultAddress)
				a.Delete("/{id}", cfg.AddressHandler.DeleteAddress)
			})

			// Guest Claims Sub-routes
			if cfg.ClaimHandler != nil {
				p.Route("/guest-claims", func(gc chi.Router) {
					gc.Post("/", cfg.ClaimHandler.CreateClaim)
					gc.Get("/{order_id}", cfg.ClaimHandler.GetClaimStatus)
				})
			}

		})

		// Admin & HR Routes
		api.Route("/admin", func(adm chi.Router) {
			adm.Route("/employees", func(e chi.Router) {
				e.With(middleware.RequirePermission("EMPLOYEE_PROFILE_VIEW")).Get("/", cfg.EmployeeHandler.ListEmployees)
				e.With(middleware.RequirePermission("EMPLOYEE_PROFILE_CREATE")).Post("/", cfg.EmployeeHandler.CreateEmployee)
				e.With(middleware.RequirePermission("EMPLOYEE_COMPLIANCE_VIEW")).Get("/compliance", cfg.EmployeeHandler.GetCompliance)
				e.With(middleware.RequirePermission("EMPLOYEE_PROFILE_VIEW")).Get("/{id}", cfg.EmployeeHandler.GetEmployeeDetail)
			})
			if cfg.AdminCustomerHandler != nil {
				adm.Route("/customers", func(c chi.Router) {
					c.With(middleware.RequirePermission(PermissionCustomerProfileView)).Get("/", cfg.AdminCustomerHandler.ListCustomers)
					c.With(middleware.RequirePermission(PermissionCustomerProfileView)).Get("/{id}", cfg.AdminCustomerHandler.GetCustomer)
				})
			}
		})
	})

	return r
}

func healthCheck(pool *pgxpool.Pool, redisClient *redis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		dbErr := pool.Ping(ctx)
		redisErr := redisClient.Ping(ctx).Err()

		if dbErr != nil || redisErr != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"status": "unhealthy",
				"db":     dbErr == nil,
				"redis":  redisErr == nil,
			})
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"status": "healthy",
			"db":     true,
			"redis":  true,
		})
	}
}

func readinessCheck(pool *pgxpool.Pool, redisClient *redis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
		defer cancel()

		if err := pool.Ping(ctx); err != nil {
			writeJSONError(w, http.StatusServiceUnavailable, "database not ready")
			return
		}
		if err := redisClient.Ping(ctx).Err(); err != nil {
			writeJSONError(w, http.StatusServiceUnavailable, "redis not ready")
			return
		}

		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	}
}
