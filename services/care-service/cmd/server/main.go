package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/config"
	"github.com/omamx/care-service/internal/domain"
	carekafka "github.com/omamx/care-service/internal/infrastructure/kafka"
	"github.com/omamx/care-service/internal/infrastructure/scanner"
	"github.com/omamx/care-service/internal/infrastructure/storage"
	"github.com/omamx/care-service/internal/infrastructure/telemetry"
	careInspection "github.com/omamx/care-service/internal/inspection"
	"github.com/omamx/care-service/internal/media"
	careRefunds "github.com/omamx/care-service/internal/refunds"
	postgresrepo "github.com/omamx/care-service/internal/repository/postgres"
	careReturns "github.com/omamx/care-service/internal/returns"
	careShipping "github.com/omamx/care-service/internal/shipping"
	"github.com/omamx/care-service/internal/tickets"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/omamx/care-service/internal/worker"
	"github.com/omamx/care-service/migrations"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// Media verification spools candidate bytes before scanning. Check the same
// temporary directory at startup, including in read-only containers.
func checkMediaScratch(dir string) error {
	f, err := os.CreateTemp(dir, "care-probe-*")
	if err != nil {
		return err
	}
	_, writeErr := f.Write([]byte{0})
	return errors.Join(writeErr, f.Close(), os.Remove(f.Name()))
}

func main() {
	zerolog.TimeFieldFormat = time.RFC3339Nano
	log.Logger = zerolog.New(os.Stdout).With().Timestamp().Str("service", "care-service").Logger()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("invalid configuration")
	}
	holdReadEnabled := os.Getenv("CARE_RETURN_HOLD_REVISIONS_ENABLED") == "true"
	holdReadToken := strings.TrimSpace(os.Getenv("CARE_ORDER_HOLD_READER_TOKEN"))
	cancellationEnabled := os.Getenv("CARE_RETURN_CANCELLATION_PROOFS_ENABLED") == "true"
	cancellationToken := strings.TrimSpace(os.Getenv("CARE_ORDER_CANCELLATION_READER_TOKEN"))
	if cancellationEnabled && (len(cancellationToken) < 32 || strings.IndexFunc(cancellationToken, func(c rune) bool { return c < 33 || c > 126 }) >= 0 || cancellationToken == cfg.InternalToken || cancellationToken == holdReadToken || cancellationToken == cfg.OrderInternalToken || cancellationToken == cfg.OrderAdmissionToken) {
		log.Fatal().Msg("Care cancellation proof reader requires a distinct printable credential of at least 32 bytes")
	}
	if holdReadEnabled && (len(holdReadToken) < 32 || holdReadToken == cfg.InternalToken) {
		log.Fatal().Msg("Care hold proof reader requires a separate credential of at least 32 bytes")
	}
	intakeCancelEnabled := os.Getenv("CARE_RETURN_INTAKE_CANCELLATIONS_ENABLED") == "true"
	var intakeReleaseClient *careReturns.HTTPOrderClient
	if intakeCancelEnabled {
		commandToken := os.Getenv("CARE_ORDER_CANCELLATION_COMMAND_TOKEN")
		bad := !cancellationEnabled || cfg.OIDCIssuer == "" || len(commandToken) < 32 || strings.IndexFunc(commandToken, func(c rune) bool { return c < 33 || c > 126 }) >= 0
		for _, other := range []string{cfg.InternalToken, holdReadToken, cancellationToken, cfg.OrderInternalToken, cfg.OrderAdmissionToken} {
			if commandToken == other {
				bad = true
			}
		}
		if bad {
			log.Fatal().Msg("Staff intake cancellation requires OIDC, private proof reads and a distinct command credential")
		}
		intakeReleaseClient, err = careReturns.NewHTTPOrderReleaseClient(cfg.OrderServiceBaseURL, commandToken, os.Getenv("CARE_ORDER_CANCELLATION_ALLOW_INSECURE_HTTP") == "true")
		if err != nil {
			log.Fatal().Msg("Invalid Order cancellation command origin")
		}
	}
	if level, parseErr := zerolog.ParseLevel(cfg.LogLevel); parseErr == nil {
		log.Logger = log.Logger.Level(level)
	}
	rootCtx, cancelRoot := context.WithCancel(context.Background())
	defer cancelRoot()

	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("parse database configuration")
	}
	poolConfig.MaxConns = cfg.DBMaxConns
	poolConfig.MinConns = cfg.DBMinConns
	poolConfig.MaxConnIdleTime = cfg.DBMaxConnIdle
	pool, err := pgxpool.NewWithConfig(rootCtx, poolConfig)
	if err != nil {
		log.Fatal().Err(err).Msg("open PostgreSQL pool")
	}
	defer pool.Close()
	startupCtx, cancelStartup := context.WithTimeout(rootCtx, 15*time.Second)
	defer cancelStartup()
	if err := pool.Ping(startupCtx); err != nil {
		log.Fatal().Err(err).Msg("PostgreSQL is required at startup")
	}
	if err := migrations.Verify(startupCtx, pool); err != nil {
		log.Fatal().Err(err).Msg("Care schema verification failed")
	}
	cancelStartup()
	shutdownTelemetry, err := telemetry.Init(rootCtx, telemetry.Config{
		Endpoint: cfg.OTLPEndpoint, Insecure: cfg.OTLPInsecure, ServiceName: cfg.OTelServiceName,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("initialize telemetry")
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTelemetry(ctx); err != nil {
			log.Error().Err(err).Msg("shutdown telemetry")
		}
	}()
	if err := telemetry.RegisterPostgresPoolMetrics(pool); err != nil {
		log.Fatal().Err(err).Msg("register PostgreSQL pool metrics")
	}

	objectStorage, err := storage.NewS3(storage.S3Config{
		Endpoint: cfg.S3Endpoint, PublicEndpoint: cfg.S3PublicEndpoint,
		AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
		Bucket: cfg.S3Bucket, Region: cfg.S3Region, UseSSL: cfg.S3UseSSL,
		AutoCreateBucket: cfg.S3AutoCreateBucket,
	})
	if err != nil {
		log.Fatal().Err(err).Msg("create object storage client")
	}
	if err := objectStorage.EnsureBucket(rootCtx); err != nil {
		log.Fatal().Err(err).Msg("ensure private media bucket")
	}

	if err := checkMediaScratch(""); err != nil {
		log.Fatal().Msg("media verification requires a writable temporary directory")
	}
	mediaRepository := postgresrepo.NewMediaRepository(pool)
	ticketRepository := postgresrepo.NewTicketRepository(pool, cfg.KafkaCareTopic, cfg.TicketReopenWindow)
	var malwareScanner domain.MalwareScanner = scanner.Noop{}
	if cfg.ScannerMode == "clamav" {
		client, err := scanner.NewClamAV(cfg.ClamAV, objectStorage)
		if err != nil {
			log.Fatal().Msg("invalid ClamAV configuration")
		}
		probeCtx, cancel := context.WithTimeout(rootCtx, 10*time.Second)
		err = client.Health(probeCtx)
		cancel()
		if err != nil {
			log.Fatal().Msg("ClamAV startup check failed: verify connectivity, protocol support and signature freshness")
		}
		malwareScanner = client
	}
	mediaService := media.NewService(mediaRepository, objectStorage, malwareScanner, media.Config{
		Bucket: cfg.S3Bucket, UploadTTL: cfg.MediaUploadURLTTL,
		AccessTTL: cfg.MediaAccessURLTTL, OrphanTTL: cfg.MediaOrphanTTL,
	})
	var ownership tickets.OrderOwnershipVerifier
	if os.Getenv("CARE_ORDER_OWNERSHIP_URL") == "" && os.Getenv("CARE_ORDER_OWNERSHIP_TOKEN") != "" {
		log.Fatal().Msg("Order ownership origin and token must be configured together")
	}
	if origin := os.Getenv("CARE_ORDER_OWNERSHIP_URL"); origin != "" {
		ownership, err = tickets.NewHTTPOrderOwnership(origin, os.Getenv("CARE_ORDER_OWNERSHIP_TOKEN"))
		if err != nil {
			log.Fatal().Err(err).Msg("invalid Order ownership configuration")
		}
	}
	ticketService := tickets.NewService(ticketRepository, ownership)
	staffTicketService := tickets.NewStaffService(ticketRepository, cfg.TicketReopenWindow)
	var orderContextProvider careReturns.OrderContextProvider
	if cfg.OrderServiceBaseURL != "" {
		orderContextProvider, err = careReturns.NewHTTPOrderClient(cfg.OrderServiceBaseURL, cfg.OrderInternalToken, nil)
		if err != nil {
			log.Fatal().Err(err).Msg("invalid Order return-context client configuration")
		}
	}
	var shippingClient *careShipping.Client
	if cfg.ShippingServiceBaseURL != "" {
		shippingClient, err = careShipping.NewClientWithCarrier(cfg.ShippingServiceBaseURL, cfg.ShippingInternalToken, cfg.ReturnCarrier, nil)
		if err != nil {
			log.Fatal().Err(err).Msg("invalid Shipping return-shipment client configuration")
		}
	}
	returnService := careReturns.NewService(postgresrepo.NewReturnRepository(pool).WithDecisionEvents(cfg.ReturnDecisionEventsEnabled), orderContextProvider, shippingClient).WithExchangeIntake(cfg.ExchangeIntake)
	if cfg.ReturnInspectionRequestsEnabled || cfg.ReturnCustodyReadEnabled {
		client, err := careInspection.NewClient(cfg.InventoryInspectionOrigin, cfg.InventoryInspectionToken, cfg.InventoryInspectionAllowHTTP, nil)
		if err != nil {
			log.Fatal().Msg("invalid Inventory inspection request configuration")
		}
		returnService.WithInspection(client)
		returnService.WithCustody(client)
	}
	if cfg.ReturnAdmissionsEnabled {
		admissionClient, err := careReturns.NewHTTPOrderAdmissionClient(cfg.OrderServiceBaseURL, cfg.OrderAdmissionToken, nil)
		if err != nil {
			log.Fatal().Err(err).Msg("invalid Order admission client configuration")
		}
		returnService.WithAdmission(admissionClient)
	}
	var staffAuthenticator httpapi.StaffAuthenticator
	if cfg.OIDCIssuer != "" {
		staffAuthenticator, err = httpapi.NewJWTStaffAuthenticator(cfg.OIDCIssuer, cfg.OIDCAudience, cfg.OIDCJWKSURL, cfg.QAReplacementWarehouseID)
		if err != nil {
			log.Fatal().Err(err).Msg("invalid Care OIDC configuration")
		}
	}

	producer := carekafka.NewProducer(cfg.KafkaBrokers)
	defer producer.Close()
	outbox := worker.NewOutbox(pool, producer, cfg.OutboxPollInterval, cfg.OutboxBatchSize)
	outbox.SetLagCallback(httpapi.OutboxLag.Set)
	outbox.Start(rootCtx)
	var dispositionDone chan struct{}
	if cfg.ReturnDispositionEventsEnabled {
		dispositionDone = make(chan struct{})
		go func() {
			defer close(dispositionDone)
			worker.RunReturnDispositions(rootCtx, cfg.KafkaBrokers, postgresrepo.NewReturnRepository(pool))
		}()
	}
	var examinationDone chan struct{}
	if cfg.ReturnExaminationEventsEnabled {
		examinationDone = make(chan struct{})
		go func() {
			defer close(examinationDone)
			worker.RunReturnExaminations(rootCtx, cfg.KafkaBrokers, postgresrepo.NewReturnRepository(pool))
		}()
	}
	slaAlerts := worker.NewSLAAlerts(
		pool, cfg.KafkaCareTopic, cfg.SLAAlertPollInterval,
		cfg.SLANearBreachWindow, cfg.SLAAlertBatchSize,
	)
	slaAlerts.Start(rootCtx)
	mediaCleanup := worker.NewMediaCleanup(
		pool, objectStorage, cfg.MediaCleanupPollInterval, cfg.MediaCleanupBatchSize,
	)
	mediaCleanup.Start(rootCtx)
	businessMetrics := worker.NewBusinessMetrics(pool, cfg.BusinessMetricsInterval)
	businessMetrics.Start(rootCtx)
	var intakeHandler *httpapi.IntakeCancellationHandler
	var refundDone chan struct{}
	if cfg.RefundRequestsEnabled {
		refundClient, err := careRefunds.NewClient(cfg.OrderServiceBaseURL, cfg.OrderRefundToken, nil)
		if err != nil {
			log.Fatal().Err(err).Msg("invalid Order refund client configuration")
		}
		refundDone = make(chan struct{})
		go func() {
			defer close(refundDone)
			worker.RunRefundRequests(rootCtx, postgresrepo.NewReturnRepository(pool), refundClient)
		}()
	}
	var pickupDone chan struct{}
	if cfg.ReturnPickupRecoveryEnabled {
		pickupDone = make(chan struct{})
		go func() {
			defer close(pickupDone)
			worker.RunReturnPickups(rootCtx, postgresrepo.NewReturnRepository(pool), returnService)
		}()
	}
	var intakeDone chan struct{}
	if intakeCancelEnabled {
		repo := postgresrepo.NewReturnRepository(pool)
		intakeHandler = &httpapi.IntakeCancellationHandler{Repository: repo}
		intakeDone = make(chan struct{})
		go func() { defer close(intakeDone); worker.RunIntakeReleases(rootCtx, repo, intakeReleaseClient) }()
	}

	var disposalHandler *httpapi.ReturnDisposalHandler
	if cfg.ReturnDispositionEventsEnabled {
		disposalHandler = &httpapi.ReturnDisposalHandler{Repository: postgresrepo.NewReturnRepository(pool)}
	}
	var replacementHandler *httpapi.ReplacementHandler
	if cfg.ExchangeIntake && os.Getenv("CARE_QA_REPLACEMENTS_ENABLED") == "true" {
		replacementHandler = &httpapi.ReplacementHandler{Repository: postgresrepo.NewReturnRepository(pool)}
	}
	var refundHandler *httpapi.ReturnRefundHandler
	if cfg.RefundRequestsEnabled {
		refundHandler = &httpapi.ReturnRefundHandler{Repository: postgresrepo.NewReturnRepository(pool)}
	}
	var pickupHandler *httpapi.ReturnPickupHandler
	if cfg.ReturnPickupOperationsEnabled {
		pickupHandler = &httpapi.ReturnPickupHandler{Repository: postgresrepo.NewReturnRepository(pool)}
	}
	handler := httpapi.NewRouter(httpapi.RouterConfig{
		ReturnExaminationReadEnabled:    cfg.ReturnExaminationReadEnabled,
		ReturnInspectionRequestsEnabled: cfg.ReturnInspectionRequestsEnabled,
		ReturnCustodyReadEnabled:        cfg.ReturnCustodyReadEnabled,
		CustomerReturnCreateEnabled:     cfg.CustomerReturnCreateEnabled,
		CustomerIntakeHistoryEnabled:    cfg.CustomerIntakeHistoryEnabled,
		CustomerIntakeHistoryReader:     postgresrepo.NewReturnRepository(pool),
		ReturnIntakeOptionsEnabled:      cfg.ReturnIntakeOptionsEnabled,
		ReturnPickupHandler:             pickupHandler,
		ReturnRefundHandler:             refundHandler,
		ReplacementHandler:              replacementHandler,
		ReturnDisposalHandler:           disposalHandler,
		IntakeCancellationHandler:       intakeHandler,
		ReturnCancellationEnabled:       cancellationEnabled,
		ReturnCancellationToken:         cancellationToken,
		ReturnCancellationReader:        postgresrepo.NewReturnRepository(pool),
		ReturnHoldReader:                postgresrepo.NewReturnRepository(pool),
		ReturnHoldEnabled:               holdReadEnabled,
		ReturnHoldToken:                 holdReadToken,
		InternalToken:                   cfg.InternalToken,
		StaffAuthenticator:              staffAuthenticator,
		RateLimitPerSecond:              cfg.RateLimitPerSecond, RateLimitBurst: cfg.RateLimitBurst,
		Pool: pool, Storage: objectStorage,
		MediaHandler:       httpapi.NewMediaHandler(mediaService),
		TicketHandler:      httpapi.NewTicketHandler(ticketService),
		StaffTicketHandler: httpapi.NewStaffTicketHandler(staffTicketService).WithMedia(mediaService),
		ReturnHandler:      httpapi.NewReturnHandler(returnService).WithMedia(mediaService),
	})
	server := &http.Server{
		Addr:              fmt.Sprintf(":%s", cfg.HTTPPort),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverError := make(chan error, 1)
	go func() {
		log.Info().Str("port", cfg.HTTPPort).Msg("Care Service HTTP server listening")
		serverError <- server.ListenAndServe()
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	select {
	case signal := <-signals:
		log.Info().Str("signal", signal.String()).Msg("shutdown requested")
	case err := <-serverError:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Error().Err(err).Msg("HTTP server stopped unexpectedly")
		}
	}

	cancelRoot()
	if examinationDone != nil {
		<-examinationDone
	}
	if dispositionDone != nil {
		<-dispositionDone
	}
	if refundDone != nil {
		select {
		case <-refundDone:
		case <-time.After(5 * time.Second):
		}
	}
	if pickupDone != nil {
		select {
		case <-pickupDone:
		case <-time.After(5 * time.Second):
		}
	}
	if intakeDone != nil {
		select {
		case <-intakeDone:
		case <-time.After(5 * time.Second):
		}
	}
	businessMetrics.Stop()
	mediaCleanup.Stop()
	slaAlerts.Stop()
	outbox.Stop()
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("HTTP server graceful shutdown failed")
	}
}
