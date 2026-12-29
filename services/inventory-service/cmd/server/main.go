package main

import (
	"context"
	"crypto/rsa"
	"database/sql"
	"dut-pbl6/inventory-service/internal/presentation/httpapi"
	"dut-pbl6/inventory-service/internal/returninspection"
	"errors"
	"fmt"
	"github.com/golang-jwt/jwt/v5"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"dut-pbl6/inventory-service/internal/application/port"
	"dut-pbl6/inventory-service/internal/application/usecase"
	"dut-pbl6/inventory-service/internal/domain/entity"
	kafkainfra "dut-pbl6/inventory-service/internal/infrastructure/kafka"
	"dut-pbl6/inventory-service/internal/infrastructure/postgres"
	redisinfra "dut-pbl6/inventory-service/internal/infrastructure/redis"
	"dut-pbl6/inventory-service/internal/infrastructure/worker"
	presentationgrpc "dut-pbl6/inventory-service/internal/presentation/grpc"
	presentationkafka "dut-pbl6/inventory-service/internal/presentation/kafka"
	"dut-pbl6/inventory-service/migrations"
	inventoryv1 "dut-pbl6/inventory-service/pkg/proto/inventory/v1"
	packingv1 "dut-pbl6/inventory-service/pkg/proto/packing/v1"
	traceabilityv1 "dut-pbl6/inventory-service/pkg/proto/traceability/v1"
	"runtime/debug"

	_ "github.com/lib/pq"
	goredis "github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

func getEnv(key, defaultVal string) string {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		return val
	}
	return defaultVal
}

// recoveryUnaryServerInterceptor intercepts RPC calls and catches any runtime panics,
// logging the error and stack trace and returning an Internal error to prevent process crashes.
func recoveryUnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (resp any, err error) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[gRPC Panic Recovery] Panic recovered in method %s: %v\nStack trace:\n%s",
					info.FullMethod, r, debug.Stack())
				err = status.Errorf(codes.Internal, "internal server error")
			}
		}()
		return handler(ctx, req)
	}
}

// recoveryStreamServerInterceptor intercepts streaming RPC calls and catches any runtime panics,
// logging the error and stack trace and returning an Internal error.
func recoveryStreamServerInterceptor() grpc.StreamServerInterceptor {
	return func(
		srv any,
		ss grpc.ServerStream,
		info *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) (err error) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[gRPC Stream Panic Recovery] Panic recovered in stream method %s: %v\nStack trace:\n%s",
					info.FullMethod, r, debug.Stack())
				err = status.Errorf(codes.Internal, "internal server error")
			}
		}()
		return handler(srv, ss)
	}
}

func main() {
	disposalEnabled, disposalConfigError := returninspection.DisposalSettings(os.Getenv("INVENTORY_RETURN_DISPOSAL_ENABLED"), os.Getenv("INVENTORY_RETURN_RECEIVING_WAREHOUSE_ID"), os.Getenv("INVENTORY_ADMIN_HTTP_ADDR"))
	if disposalConfigError != nil {
		log.Fatal(disposalConfigError)
	}
	goodsEnabled, goodsConfigError := returninspection.GoodsSettings(os.Getenv("INVENTORY_RETURN_GOODS_ENABLED"), os.Getenv("INVENTORY_RETURN_RECEIVING_WAREHOUSE_ID"), os.Getenv("INVENTORY_ADMIN_HTTP_ADDR"))
	if goodsConfigError != nil {
		log.Fatal(goodsConfigError)
	}
	examinationsEnabled, examinationsError := returninspection.ExaminationSettings(os.Getenv("INVENTORY_RETURN_EXAMINATIONS_ENABLED"), os.Getenv("INVENTORY_RETURN_RECEIVING_WAREHOUSE_ID"), os.Getenv("INVENTORY_ADMIN_HTTP_ADDR"))
	if examinationsError != nil {
		log.Fatal(examinationsError)
	}
	inspectionConfig, inspectionErr := returninspection.Listener(os.Getenv("INVENTORY_RETURN_INSPECTIONS_ENABLED"), os.Getenv("INVENTORY_RETURN_INSPECTION_HTTP_ADDR"), os.Getenv("INVENTORY_CARE_INSPECTION_TOKEN"))
	if inspectionErr != nil {
		log.Fatal(inspectionErr)
	}
	custodyFlag := os.Getenv("INVENTORY_RETURN_CUSTODY_READ_ENABLED")
	if (custodyFlag != "" && custodyFlag != "true" && custodyFlag != "false") || (custodyFlag == "true" && !inspectionConfig.Enabled) {
		log.Fatal("custody reads require a valid flag and the private inspection listener")
	}
	if inspectionConfig.Enabled {
		for _, name := range []string{"INVENTORY_ORDER_TOKEN", "INVENTORY_CATALOG_TOKEN", "INVENTORY_TRACEABILITY_TOKEN"} {
			if inspectionConfig.Token == os.Getenv(name) {
				log.Fatal("inspection listener requires a separate Care credential")
			}
		}
	}
	portStr := getEnv("PORT", "8001")
	dbURL := getEnv("DB_URL", "postgres://postgres:postgrespassword@localhost:5432/om_inventory_db?sslmode=disable")
	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")
	redisPassword := getEnv("REDIS_PASSWORD", "redispassword")
	kafkaBrokersStr := getEnv("KAFKA_BROKERS", "") // e.g. "localhost:9092"
	returnDeliveryEnabled, deliveryConfigError := returninspection.DeliveryEnabled(os.Getenv("INVENTORY_RETURN_EVENT_DELIVERY_ENABLED"), kafkaBrokersStr)
	if deliveryConfigError != nil {
		log.Fatal(deliveryConfigError)
	}
	procurementEnabled := getEnv("INVENTORY_PROCUREMENT_ENABLED", "false") == "true"
	procurementWarehouseMap := os.Getenv("INVENTORY_PROCUREMENT_WAREHOUSE_MAP")
	if procurementEnabled && kafkaBrokersStr == "" {
		log.Fatal("Procurement consumer requires KAFKA_BROKERS")
	}

	log.Printf("[InventoryService] Starting gRPC service on port %s...", portStr)

	// 1. Initialize PostgreSQL Connection Pool
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("[InventoryService] Failed to open database connection: %v", err)
	}
	defer db.Close()

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)

	schemaCtx, cancelSchema := context.WithTimeout(context.Background(), 30*time.Second)
	err = migrations.Verify(schemaCtx, db)
	cancelSchema()
	if err != nil {
		log.Fatalf("[InventoryService] Schema verification failed: %v", err)
	}

	// 2. Initialize Redis Client & Distributed Lock Adapter
	rdb := goredis.NewClient(&goredis.Options{
		Addr:     redisAddr,
		Password: redisPassword,
	})
	defer rdb.Close()

	redisAdapter := redisinfra.NewGoRedisAdapter(rdb)
	lockService := redisinfra.NewRedlockService(redisAdapter)

	// 3. Initialize Repositories and Transaction Manager
	repo := postgres.NewPostgresInventoryRepository(db)
	outboxRepo := postgres.NewPostgresOutboxRepository(db)
	idempRepo := postgres.NewPostgresIdempotencyRepository(db)
	txManager := postgres.NewPostgresTxManager(db)

	// 4. Initialize Kafka Event Publisher (Producer)
	var eventPublisher port.EventPublisher
	if kafkaBrokersStr != "" {
		brokers := strings.Split(kafkaBrokersStr, ",")
		log.Printf("[InventoryService] Initializing Kafka Producer with brokers: %v", brokers)
		eventPublisher = kafkainfra.NewKafkaProducer(brokers)
	} else {
		log.Printf("[InventoryService] KAFKA_BROKERS not set; using LogEventPublisher fallback.")
		eventPublisher = kafkainfra.NewLogEventPublisher()
	}
	defer eventPublisher.Close()

	// 5. Wire Application Use Cases
	reserveStockUC := usecase.NewReserveStockUseCase(repo, txManager, lockService, outboxRepo)
	releaseReservationUC := usecase.NewReleaseReservationUseCase(repo, txManager, lockService, outboxRepo)
	commitStockUC := usecase.NewCommitStockDeductionUseCase(repo, txManager, lockService, outboxRepo)
	getStockLevelUC := usecase.NewGetStockLevelUseCase(repo)
	getBatchFEFOUC := usecase.NewGetBatchFEFODetailsUseCase(repo)

	// 6. Launch Background Workers
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	var returnDeliveryDone chan struct{}
	var returnDisposalDone chan struct{}
	if returnDeliveryEnabled {
		producer := kafkainfra.NewReturnExaminationProducer(strings.Split(kafkaBrokersStr, ","))
		defer producer.Close()
		returnDeliveryDone = make(chan struct{})
		go func() {
			defer close(returnDeliveryDone)
			returninspection.ExaminationDelivery{Store: returninspection.Store{DB: db}, Publisher: producer}.Run(workerCtx)
		}()
		// Same gate: disposal results leave through their own acknowledged producer.
		disposalProducer := kafkainfra.NewReturnDisposalProducer(strings.Split(kafkaBrokersStr, ","))
		defer disposalProducer.Close()
		disposalDone := make(chan struct{})
		go func() {
			defer close(disposalDone)
			returninspection.DisposalDelivery{Store: returninspection.Store{DB: db}, Publisher: disposalProducer}.Run(workerCtx)
		}()
		returnDisposalDone = disposalDone
	}

	if procurementEnabled {
		mappings, err := presentationkafka.ProcurementWarehouseMap(procurementWarehouseMap)
		if err != nil {
			log.Fatal(err)
		}
		units, err := presentationkafka.ProcurementUnitMap(os.Getenv("INVENTORY_PROCUREMENT_UNIT_MAP"))
		if err != nil {
			log.Fatal(err)
		}
		go presentationkafka.RunProcurementConsumer(workerCtx, strings.Split(kafkaBrokersStr, ","), db, mappings, units)
	}

	if !procurementEnabled {
		log.Print("[Inventory Procurement] consumer disabled: INVENTORY_PROCUREMENT_ENABLED=false")
	}
	if addr := os.Getenv("INVENTORY_METRICS_ADDR"); addr != "" {
		metricsServer := &http.Server{Addr: addr, Handler: presentationkafka.ProcurementMonitor(procurementEnabled), ReadHeaderTimeout: 5 * time.Second}
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			log.Fatal(err)
		}
		defer metricsServer.Close()
		go func() {
			if err := metricsServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("Inventory metrics server: %v", err)
			}
		}()
	}

	// 6.1 Transactional Outbox Publisher Worker
	outboxWorker := worker.NewOutboxPublisherWorker(outboxRepo, eventPublisher)
	if kafkaBrokersStr == "" {
		log.Printf("[InventoryService] Kafka disabled; durable outbox records remain PENDING.")
	} else if err := outboxWorker.Start(workerCtx); err != nil {
		log.Printf("[InventoryService] Warning: Failed to start OutboxPublisherWorker: %v", err)
	} else {
		log.Printf("[InventoryService] OutboxPublisherWorker started.")
	}

	// 6.2 TTL Reservation Cleanup Worker (every 60s)
	cleanupWorker := worker.NewTTLReservationCleanupWorker(repo, releaseReservationUC)
	if err := cleanupWorker.Start(workerCtx); err != nil {
		log.Printf("[InventoryService] Warning: Failed to start TTLReservationCleanupWorker: %v", err)
	} else {
		log.Printf("[InventoryService] TTLReservationCleanupWorker started.")
	}

	// 6.3 Expiry Check Worker (every 24h, threshold 45 days)
	expiryWorker := worker.NewExpiryCheckWorker(repo, txManager, outboxRepo)
	if err := expiryWorker.Start(workerCtx); err != nil {
		log.Printf("[InventoryService] Warning: Failed to start ExpiryCheckWorker: %v", err)
	} else {
		log.Printf("[InventoryService] ExpiryCheckWorker started.")
	}

	// 6.4 Kafka Consumer (OrderPaid event listener) if Kafka brokers configured
	var consumerListener *presentationkafka.KafkaConsumerListener
	if kafkaBrokersStr != "" {
		brokers := strings.Split(kafkaBrokersStr, ",")
		orderPaidHandler := presentationkafka.NewOrderPaidHandler(commitStockUC, idempRepo)
		reader := presentationkafka.NewSegmentioReaderAdapter(brokers, entity.TopicOrderEvents, "inventory-service-order-paid-group")
		consumerListener = presentationkafka.NewKafkaConsumerListener(reader, orderPaidHandler)
		if err := consumerListener.Start(workerCtx); err != nil {
			log.Printf("[InventoryService] Warning: Failed to start KafkaConsumerListener: %v", err)
		} else {
			log.Printf("[InventoryService] KafkaConsumerListener started on topic '%s'.", entity.TopicOrderEvents)
		}
	}

	// 7. Initialize gRPC Presentation Handler & Register Service
	grpcHandler := presentationgrpc.NewInventoryGRPCHandler(
		reserveStockUC,
		releaseReservationUC,
		getStockLevelUC,
		getBatchFEFOUC,
	)

	serverOptions := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(recoveryUnaryServerInterceptor()),
		grpc.ChainStreamInterceptor(recoveryStreamServerInterceptor()),
	}
	var serviceHandler inventoryv1.InventoryServiceServer = grpcHandler
	if getEnv("INVENTORY_TERMINAL_ENABLED", "false") == "true" {
		token := os.Getenv("INVENTORY_ORDER_TOKEN")
		if len(token) < 32 {
			log.Fatal("terminal profile requires INVENTORY_ORDER_TOKEN of at least 32 bytes")
		}
		tlsCredentials, err := credentials.NewServerTLSFromFile(os.Getenv("INVENTORY_TLS_CERT"), os.Getenv("INVENTORY_TLS_KEY"))
		if err != nil {
			log.Fatal("terminal profile requires valid TLS certificate and key")
		}
		var tableExists bool
		if err := db.QueryRow("SELECT to_regclass('inventory_terminal') IS NOT NULL").Scan(&tableExists); err != nil || !tableExists {
			log.Fatal("apply terminal migration before enabling profile")
		}
		catalogToken := os.Getenv("INVENTORY_CATALOG_TOKEN")
		if catalogToken != "" && (len(catalogToken) < 32 || catalogToken == token) {
			log.Fatal("Catalog read credential must be distinct from Order and at least 32 bytes")
		}
		if _, err := db.Exec("SELECT inventory_sellable_quantity(NULL,statement_timestamp())"); err != nil {
			log.Fatal("apply stock projection migration 000004 before enabling terminal profile")
		}
		serverOptions = append(serverOptions, grpc.Creds(tlsCredentials))
		terminal := &presentationgrpc.TerminalServer{InventoryServiceServer: grpcHandler, DB: db, Token: token, CatalogToken: catalogToken}
		serviceHandler = terminal
		go terminal.RunExpiry(workerCtx)
	}
	grpcServer := grpc.NewServer(serverOptions...)
	traceabilityToken := os.Getenv("INVENTORY_TRACEABILITY_TOKEN")
	if terminal, ok := serviceHandler.(*presentationgrpc.TerminalServer); ok && os.Getenv("INVENTORY_FULFILLMENT_TOKEN_FILE") != "" {
		var packingSchema bool
		if e := db.QueryRow("SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='batches' AND column_name='version')").Scan(&packingSchema); e != nil || !packingSchema {
			log.Fatal("apply packing migration 000003 before enabling Fulfillment reads")
		}
		packingToken, e := os.ReadFile(os.Getenv("INVENTORY_FULFILLMENT_TOKEN_FILE"))
		if e != nil || len(strings.TrimSpace(string(packingToken))) < 32 {
			log.Fatal("valid Fulfillment packing credential required")
		}
		if strings.TrimSpace(string(packingToken)) == traceabilityToken {
			log.Fatal("Fulfillment and Traceability credentials must be distinct")
		}
		packingv1.RegisterInventoryPackingInputsCandidateServer(grpcServer, &presentationgrpc.PackingServer{Terminal: terminal, Token: strings.TrimSpace(string(packingToken))})
	}
	inventoryv1.RegisterInventoryServiceServer(grpcServer, serviceHandler)
	if traceabilityToken != "" {
		terminal, ok := serviceHandler.(*presentationgrpc.TerminalServer)
		if !ok || len(traceabilityToken) < 32 || traceabilityToken == terminal.Token || traceabilityToken == terminal.CatalogToken {
			log.Fatal("Traceability source requires the TLS terminal profile and a separate credential")
		}
		var hasBatchVersion bool
		if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='batches' AND column_name='version')").Scan(&hasBatchVersion); err != nil || !hasBatchVersion {
			log.Fatal("apply Inventory migration 000003 before enabling Traceability reads")
		}
		traceabilityv1.RegisterBatchSourceServer(grpcServer, &presentationgrpc.TraceabilitySource{DB: db, Token: traceabilityToken})
	}
	reflection.Register(grpcServer)

	// 8. Bind TCP Listener
	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", portStr))
	if err != nil {
		log.Fatalf("[InventoryService] Failed to listen on port %s: %v", portStr, err)
	}

	// 9. Start gRPC Server in background goroutine
	go func() {
		log.Printf("[InventoryService] gRPC server listening at %s", lis.Addr().String())
		if err := grpcServer.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			log.Fatalf("[InventoryService] gRPC server encountered fatal error: %v", err)
		}
	}()

	var inspectionHTTP *http.Server
	if inspectionConfig.Enabled {
		inspectionHTTP = &http.Server{Addr: inspectionConfig.Address, Handler: returninspection.HandlerWithCustody(returninspection.Store{DB: db}, inspectionConfig.Token, custodyFlag == "true"), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 64 << 10}
		listener, err := net.Listen("tcp", inspectionConfig.Address)
		if err != nil {
			log.Fatal("start private inspection request listener failed")
		}
		go func() {
			if err := inspectionHTTP.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Fatal("serve private inspection request listener failed")
			}
		}()
	}
	var adminHTTP *http.Server
	if address := os.Getenv("INVENTORY_ADMIN_HTTP_ADDR"); address != "" {
		issuer := os.Getenv("INVENTORY_STAFF_ISSUER")
		audience := getEnv("INVENTORY_STAFF_AUDIENCE", "omama-api")
		keyPEM, readErr := os.ReadFile(os.Getenv("INVENTORY_STAFF_PUBLIC_KEY_FILE"))
		var publicKey *rsa.PublicKey
		if readErr == nil {
			publicKey, readErr = jwt.ParseRSAPublicKeyFromPEM(keyPEM)
		}
		if readErr != nil || issuer == "" {
			log.Fatal("inventory admin API requires a valid issuer and RSA public key file")
		}
		var hasSchema bool
		if err := db.QueryRow("SELECT to_regclass('stock_receipts') IS NOT NULL").Scan(&hasSchema); err != nil || !hasSchema {
			log.Fatal("apply inventory migration 000005 before enabling the admin API")
		}
		mux := http.NewServeMux()
		receiptHandler := httpapi.ReceiptHandler{DB: db, Key: publicKey, Issuer: issuer, Audience: audience}
		mux.Handle("POST "+httpapi.ReceiptPath, receiptHandler)
		mux.Handle("GET "+httpapi.WorkbenchPath, httpapi.WorkbenchHandler{ReceiptHandler: receiptHandler})
		if goodsEnabled || examinationsEnabled || disposalEnabled {
			if publicKey.N.BitLen() < 2048 || audience == "" {
				log.Fatal("return goods require a strong staff RSA key and audience")
			}
		}
		goodsHandler := returninspection.GoodsHandler(returninspection.Store{DB: db}, returninspection.GoodsOptions{Enabled: goodsEnabled, WarehouseID: os.Getenv("INVENTORY_RETURN_RECEIVING_WAREHOUSE_ID"), Key: publicKey, Issuer: issuer, Audience: audience})
		adminRoot := adminWithReturnGoods(mux, goodsHandler)
		examinationHandler := returninspection.ExaminationHandler(returninspection.Store{DB: db}, returninspection.GoodsOptions{Enabled: examinationsEnabled, WarehouseID: os.Getenv("INVENTORY_RETURN_RECEIVING_WAREHOUSE_ID"), Key: publicKey, Issuer: issuer, Audience: audience})
		adminRoot = adminWithReturnExaminations(adminRoot, examinationHandler)
		disposalHandler := returninspection.DisposalHandler(returninspection.Store{DB: db}, returninspection.GoodsOptions{Enabled: disposalEnabled, WarehouseID: os.Getenv("INVENTORY_RETURN_RECEIVING_WAREHOUSE_ID"), Key: publicKey, Issuer: issuer, Audience: audience})
		adminRoot = adminWithReturnDisposal(adminRoot, disposalHandler)
		adminHTTP = &http.Server{Addr: address, Handler: adminRoot, ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second}
		listener, err := net.Listen("tcp", address)
		if err != nil {
			log.Fatalf("start inventory admin API: %v", err)
		}
		go func() {
			if err := adminHTTP.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Fatalf("serve inventory admin API: %v", err)
			}
		}()
	}

	// 10. Graceful Shutdown on SIGINT/SIGTERM
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	sig := <-stopChan
	log.Printf("[InventoryService] Received signal (%v), initiating graceful shutdown...", sig)

	// Stop workers
	workerCancel()
	if returnDeliveryDone != nil {
		<-returnDeliveryDone
	}
	if returnDisposalDone != nil {
		<-returnDisposalDone
	}
	_ = outboxWorker.Stop(3 * time.Second)
	_ = cleanupWorker.Stop(3 * time.Second)
	_ = expiryWorker.Stop(3 * time.Second)
	if consumerListener != nil {
		_ = consumerListener.Stop(3 * time.Second)
	}

	if adminHTTP != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = adminHTTP.Shutdown(ctx)
		cancel()
	}
	if inspectionHTTP != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = inspectionHTTP.Shutdown(ctx)
		cancel()
	}

	// Stop gRPC server
	shutdownDone := make(chan struct{})
	go func() {
		grpcServer.GracefulStop()
		close(shutdownDone)
	}()

	select {
	case <-shutdownDone:
		log.Println("[InventoryService] gRPC server stopped cleanly.")
	case <-time.After(10 * time.Second):
		log.Println("[InventoryService] Graceful shutdown timed out, force stopping server.")
		grpcServer.Stop()
	}

	log.Println("[InventoryService] Service shutdown complete.")
}

func adminWithReturnGoods(legacy, goods http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The additive strict route must not inherit ServeMux path-clean redirects.
		if strings.HasPrefix(r.URL.Path, returninspection.GoodsPath) {
			goods.ServeHTTP(w, r)
			return
		}
		legacy.ServeHTTP(w, r)
	})
}

func adminWithReturnExaminations(legacy, examination http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, returninspection.GoodsPath) && strings.HasSuffix(r.URL.Path, "/examination") {
			examination.ServeHTTP(w, r)
			return
		}
		legacy.ServeHTTP(w, r)
	})
}

func adminWithReturnDisposal(legacy, disposal http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Keep malformed disposal paths away from ServeMux cleaning redirects too.
		if strings.HasPrefix(r.URL.Path, returninspection.GoodsPath) && strings.Contains(r.URL.Path, "/disposal") {
			disposal.ServeHTTP(w, r)
			return
		}
		legacy.ServeHTTP(w, r)
	})
}
