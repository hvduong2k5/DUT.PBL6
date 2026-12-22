package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

type RouterConfig struct {
	ReturnExaminationReadEnabled    bool
	ReturnCustodyReadEnabled        bool
	ReturnInspectionRequestsEnabled bool
	CustomerReturnCreateEnabled     bool
	CustomerIntakeHistoryEnabled    bool
	CustomerIntakeHistoryReader     domain.CustomerIntakeHistoryReader
	ReturnIntakeOptionsEnabled      bool
	ReturnPickupHandler             *ReturnPickupHandler
	ReturnRefundHandler             *ReturnRefundHandler
	ReplacementHandler              *ReplacementHandler
	ReturnDisposalHandler           *ReturnDisposalHandler
	IntakeCancellationHandler       *IntakeCancellationHandler
	ReturnCancellationEnabled       bool
	ReturnCancellationToken         string
	ReturnCancellationReader        domain.ReturnCancellationReader
	ReturnHoldEnabled               bool
	ReturnHoldToken                 string
	ReturnHoldReader                domain.ReturnHoldReader
	InternalToken                   string
	StaffAuthenticator              StaffAuthenticator
	RateLimitPerSecond              int
	RateLimitBurst                  int
	Pool                            *pgxpool.Pool
	Storage                         domain.ObjectStorage
	MediaHandler                    *MediaHandler
	TicketHandler                   *TicketHandler
	StaffTicketHandler              *StaffTicketHandler
	ReturnHandler                   *ReturnHandler
}

func NewRouter(cfg RouterConfig) http.Handler {
	router := chi.NewRouter()
	rateLimiter := NewActorRateLimiter(cfg.RateLimitPerSecond, cfg.RateLimitBurst)
	router.Use(chimiddleware.RealIP)
	router.Use(RequestBudgets)
	router.Use(chimiddleware.Recoverer)
	router.Use(RequestContext)
	router.Use(ObserveRequests)
	router.Use(func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "care.http")
	})

	router.Get("/health/live", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "alive"})
	})
	router.Get("/health/ready", readiness(cfg.Pool, cfg.Storage))
	router.Handle("/metrics", promhttp.Handler())
	router.Get("/api/v1/internal/returns/{caseID}/hold-revisions/{revision}", returnHoldRevision(cfg))
	router.Get("/api/v1/internal/returns/{caseID}/intake-cancellation", returnCancellation(cfg))

	router.Route("/api/v1", func(api chi.Router) {
		if cfg.ReturnExaminationReadEnabled {
			api.With(examinationStableErrors, GatewayOrStaffJWTAuth(cfg.InternalToken, cfg.StaffAuthenticator), rateLimiter.Middleware).Get("/admin/returns/cases/{caseID}/examination", cfg.ReturnHandler.Examination)
		} else {
			api.With(examinationStableErrors).Get("/admin/returns/cases/{caseID}/examination", func(w http.ResponseWriter, r *http.Request) {
				writeDomainError(w, r, domain.ErrNotFound)
			})
		}
		if cfg.CustomerReturnCreateEnabled {
			api.With(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Cache-Control", "no-store")
					next.ServeHTTP(w, r)
				})
			}, TrustedGatewayAuth(cfg.InternalToken), rateLimiter.Middleware).Post("/returns/intakes", cfg.ReturnHandler.CreateAdmitted)
		} else {
			// Reserve the static path so the legacy GET /returns/{caseID}
			// wildcard cannot turn a disabled write into method-not-allowed.
			api.Post("/returns/intakes", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				writeError(w, r, http.StatusNotFound, "ROUTE_NOT_FOUND", "The requested route was not found", nil)
			})
		}
		if cfg.CustomerIntakeHistoryEnabled {
			api.With(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Cache-Control", "no-store")
					next.ServeHTTP(w, r)
				})
			}, TrustedGatewayAuth(cfg.InternalToken), rateLimiter.Middleware).Get("/returns/orders/{orderID}/intakes", customerIntakeHistory(cfg))
		}
		api.Group(func(customer chi.Router) {
			customer.Use(TrustedGatewayAuth(cfg.InternalToken), rateLimiter.Middleware)
			customer.Route("/media", func(media chi.Router) {
				media.Post("/upload-sessions", cfg.MediaHandler.CreateUploadSession)
				media.Post("/upload-sessions/{fileID}/complete", cfg.MediaHandler.Complete)
				media.Get("/{fileID}/access", cfg.MediaHandler.Access)
				media.Delete("/{fileID}", cfg.MediaHandler.Delete)
			})
			customer.Post("/tickets", cfg.TicketHandler.Create)
			customer.Get("/tickets", cfg.TicketHandler.List)
			customer.Get("/tickets/{ticketID}", cfg.TicketHandler.Get)
			customer.Post("/tickets/{ticketID}/messages", cfg.TicketHandler.AddMessage)
			customer.Post("/returns", cfg.ReturnHandler.Create)
			if cfg.ReturnIntakeOptionsEnabled {
				customer.Get("/returns/orders/{orderID}/intake-options", cfg.ReturnHandler.IntakeOptions)
			}
			if cfg.ReplacementHandler != nil {
				customer.Post("/returns/{caseID}/replacement-confirmation", cfg.ReplacementHandler.Confirm)
			}
			customer.Get("/returns", cfg.ReturnHandler.ListOwned)
			customer.Get("/returns/{caseID}", cfg.ReturnHandler.GetOwned)
			customer.Post("/returns/{caseID}/supplements", cfg.ReturnHandler.Supplement)
		})
		api.Group(func(staff chi.Router) {
			staff.Use(GatewayOrStaffJWTAuth(cfg.InternalToken, cfg.StaffAuthenticator), rateLimiter.Middleware)
			if cfg.ReplacementHandler != nil {
				staff.Get("/admin/returns/replacements", cfg.ReplacementHandler.Queue)
				staff.Post("/admin/returns/cases/{caseID}/replacement", cfg.ReplacementHandler.Issue)
			}
			if cfg.ReturnPickupHandler != nil {
				staff.Get("/admin/returns/cases/{caseID}/pickup-recovery", cfg.ReturnPickupHandler.Get)
				staff.Post("/admin/returns/cases/{caseID}/pickup-recovery/retry", cfg.ReturnPickupHandler.Retry)
			}
			if cfg.ReturnDisposalHandler != nil {
				staff.Get("/admin/returns/cases/{caseID}/disposal", cfg.ReturnDisposalHandler.Get)
			}
			if cfg.ReturnRefundHandler != nil {
				staff.Get("/admin/returns/cases/{caseID}/refund", cfg.ReturnRefundHandler.Get)
			}
			if cfg.IntakeCancellationHandler != nil {
				staff.Get("/admin/returns/intakes/{caseID}/cancellation", cfg.IntakeCancellationHandler.Get)
				staff.Post("/admin/returns/intakes/{caseID}/cancellation", cfg.IntakeCancellationHandler.Request)
				staff.Post("/admin/returns/intakes/{caseID}/cancellation/retry", cfg.IntakeCancellationHandler.Retry)
			}
			staff.With(RequirePermission("RETURN_CASE_VIEW")).Get("/admin/returns/cases", cfg.ReturnHandler.ListAdmin)
			if cfg.ReturnInspectionRequestsEnabled {
				staff.Get("/admin/returns/cases/{caseID}/inspection-request", cfg.ReturnHandler.InspectionRequest)
				staff.Post("/admin/returns/cases/{caseID}/inspection-request", cfg.ReturnHandler.InspectionRequest)
			}
			if cfg.ReturnCustodyReadEnabled {
				staff.Get("/admin/returns/cases/{caseID}/custody", cfg.ReturnHandler.Custody)
			}
			staff.With(RequirePermission("RETURN_CASE_VIEW")).Get("/admin/returns/cases/{caseID}", cfg.ReturnHandler.GetAdmin)
			staff.With(RequirePermission("RETURN_CASE_VIEW")).Get("/admin/returns/cases/{caseID}/reverse-shipment", cfg.ReturnHandler.ReverseShipment)
			staff.With(RequirePermission("RETURN_CASE_VIEW"), RequirePermission("RETURN_EVIDENCE_VIEW")).Get("/admin/returns/cases/{caseID}/evidence/{fileID}/access", cfg.ReturnHandler.EvidenceAccess)
			staff.Post("/admin/returns/cases/{caseID}/actions", cfg.ReturnHandler.Action)
			staff.With(RequirePermission("TICKET_QUEUE_VIEW")).Get("/admin/support/tickets", cfg.StaffTicketHandler.List)
			staff.With(RequirePermission("TICKET_CONVERSATION_VIEW")).Get("/admin/support/tickets/{ticketID}/attachments/{fileID}/access", cfg.StaffTicketHandler.AttachmentAccess)
			staff.With(RequirePermission("TICKET_QUEUE_VIEW")).Get("/admin/support/tickets/{ticketID}", cfg.StaffTicketHandler.Get)
			staff.With(RequirePermission("TICKET_CLAIM")).Post("/admin/support/tickets/{ticketID}/claim", cfg.StaffTicketHandler.Claim)
			staff.With(RequirePermission("TICKET_CLAIM")).Post("/admin/support/tickets/{ticketID}/release", cfg.StaffTicketHandler.Release)
			staff.With(RequirePermission("TICKET_NOTE_WRITE")).Post("/admin/support/tickets/{ticketID}/internal-notes", cfg.StaffTicketHandler.AddInternalNote)
			staff.With(RequirePermission("TICKET_REPLY")).Post("/admin/support/tickets/{ticketID}/messages", cfg.StaffTicketHandler.AddReply)
			staff.With(RequirePermission("TICKET_TRANSITION")).Post("/admin/support/tickets/{ticketID}/transitions", cfg.StaffTicketHandler.Transition)
		})
	})

	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusNotFound, "ROUTE_NOT_FOUND", "The requested route was not found", nil)
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "The HTTP method is not allowed for this route", nil)
	})

	return router
}

func readiness(pool *pgxpool.Pool, storage domain.ObjectStorage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		databaseReady := pool.Ping(ctx) == nil
		storageReady := storage.Health(ctx) == nil
		if !databaseReady || !storageReady {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"status": "not_ready", "database": databaseReady, "object_storage": storageReady,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ready", "database": true, "object_storage": true,
		})
	}
}
