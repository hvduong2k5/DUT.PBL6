package config

import (
	"errors"
	"fmt"
	"github.com/omamx/care-service/internal/infrastructure/scanner"
	"github.com/omamx/care-service/internal/inspection"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ExchangeIntake                  bool
	ReturnCarrier                   string
	ReturnExaminationReadEnabled    bool
	ReturnExaminationEventsEnabled  bool
	ReturnCustodyReadEnabled        bool
	ReturnInspectionRequestsEnabled bool
	InventoryInspectionOrigin       string
	InventoryInspectionToken        string
	InventoryInspectionAllowHTTP    bool
	Environment                     string
	HTTPPort                        string
	LogLevel                        string

	InternalToken                  string
	OrderServiceBaseURL            string
	OrderInternalToken             string
	ReturnAdmissionsEnabled        bool
	ReturnIntakeOptionsEnabled     bool
	CustomerIntakeHistoryEnabled   bool
	CustomerReturnCreateEnabled    bool
	ReturnPickupRecoveryEnabled    bool
	ReturnPickupOperationsEnabled  bool
	OrderAdmissionToken            string
	RefundRequestsEnabled          bool
	ReturnDispositionEventsEnabled bool
	ReturnDecisionEventsEnabled    bool
	OrderRefundToken               string
	ShippingServiceBaseURL         string
	ShippingInternalToken          string
	OIDCIssuer                     string
	OIDCAudience                   string
	OIDCJWKSURL                    string
	QAReplacementWarehouseID       string
	RateLimitPerSecond             int
	RateLimitBurst                 int

	DatabaseURL   string
	DBMaxConns    int32
	DBMinConns    int32
	DBMaxConnIdle time.Duration

	KafkaBrokers             []string
	KafkaCareTopic           string
	OutboxPollInterval       time.Duration
	OutboxBatchSize          int
	SLAAlertPollInterval     time.Duration
	SLANearBreachWindow      time.Duration
	SLAAlertBatchSize        int
	MediaCleanupPollInterval time.Duration
	MediaCleanupBatchSize    int
	BusinessMetricsInterval  time.Duration

	S3Endpoint         string
	S3PublicEndpoint   string
	S3AccessKey        string
	S3SecretKey        string
	S3Bucket           string
	S3Region           string
	S3UseSSL           bool
	S3AutoCreateBucket bool

	MediaUploadURLTTL  time.Duration
	MediaAccessURLTTL  time.Duration
	MediaOrphanTTL     time.Duration
	ScannerMode        string
	ClamAV             scanner.ClamAVConfig
	TicketReopenWindow time.Duration

	OTLPEndpoint    string
	OTLPInsecure    bool
	OTelServiceName string
}

func Load() (Config, error) {
	cfg := Config{
		ExchangeIntake:                  os.Getenv("CARE_SAME_SKU_EXCHANGE_ENABLED") == "true",
		ReturnCarrier:                   getString("CARE_RETURN_CARRIER", "FAKE"),
		ReturnExaminationReadEnabled:    os.Getenv("CARE_RETURN_EXAMINATION_READ_ENABLED") == "true",
		ReturnExaminationEventsEnabled:  os.Getenv("CARE_RETURN_EXAMINATION_EVENTS_ENABLED") == "true",
		ReturnCustodyReadEnabled:        os.Getenv("CARE_RETURN_CUSTODY_READ_ENABLED") == "true",
		ReturnInspectionRequestsEnabled: os.Getenv("CARE_RETURN_INSPECTION_REQUESTS_ENABLED") == "true",
		InventoryInspectionOrigin:       strings.TrimSpace(os.Getenv("CARE_INVENTORY_INSPECTION_ORIGIN")),
		InventoryInspectionToken:        os.Getenv("CARE_INVENTORY_INSPECTION_TOKEN"),
		InventoryInspectionAllowHTTP:    getBool("CARE_INVENTORY_INSPECTION_ALLOW_INSECURE_HTTP", false),
		Environment:                     getString("ENVIRONMENT", "development"),
		HTTPPort:                        getString("HTTP_PORT", "8006"),
		LogLevel:                        getString("LOG_LEVEL", "info"),

		InternalToken:                  os.Getenv("CARE_INTERNAL_TOKEN"),
		OrderServiceBaseURL:            strings.TrimRight(strings.TrimSpace(os.Getenv("CARE_ORDER_SERVICE_BASE_URL")), "/"),
		OrderInternalToken:             strings.TrimSpace(os.Getenv("CARE_ORDER_INTERNAL_TOKEN")),
		ReturnAdmissionsEnabled:        os.Getenv("CARE_RETURN_ADMISSIONS_ENABLED") == "true",
		ReturnIntakeOptionsEnabled:     os.Getenv("CARE_RETURN_INTAKE_OPTIONS_ENABLED") == "true",
		CustomerIntakeHistoryEnabled:   os.Getenv("CARE_CUSTOMER_INTAKE_HISTORY_ENABLED") == "true",
		CustomerReturnCreateEnabled:    os.Getenv("CARE_CUSTOMER_RETURN_CREATE_ENABLED") == "true",
		ReturnPickupRecoveryEnabled:    os.Getenv("CARE_RETURN_PICKUP_RECOVERY_ENABLED") == "true",
		ReturnPickupOperationsEnabled:  os.Getenv("CARE_RETURN_PICKUP_OPERATIONS_ENABLED") == "true",
		OrderAdmissionToken:            strings.TrimSpace(os.Getenv("CARE_ORDER_ADMISSION_TOKEN")),
		RefundRequestsEnabled:          os.Getenv("CARE_REFUND_REQUESTS_ENABLED") == "true",
		ReturnDispositionEventsEnabled: os.Getenv("CARE_RETURN_DISPOSITION_EVENTS_ENABLED") == "true",
		ReturnDecisionEventsEnabled:    os.Getenv("CARE_RETURN_DECISION_EVENTS_ENABLED") == "true",
		OrderRefundToken:               strings.TrimSpace(os.Getenv("CARE_ORDER_REFUND_TOKEN")),
		ShippingServiceBaseURL:         strings.TrimRight(strings.TrimSpace(os.Getenv("CARE_SHIPPING_SERVICE_BASE_URL")), "/"),
		ShippingInternalToken:          strings.TrimSpace(os.Getenv("CARE_SHIPPING_INTERNAL_TOKEN")),
		OIDCIssuer:                     strings.TrimSpace(os.Getenv("CARE_OIDC_ISSUER")),
		OIDCAudience:                   getString("CARE_OIDC_AUDIENCE", "omama-api"),
		OIDCJWKSURL:                    strings.TrimSpace(os.Getenv("CARE_OIDC_JWKS_URL")),
		QAReplacementWarehouseID:       strings.TrimSpace(os.Getenv("CARE_QA_REPLACEMENT_WAREHOUSE_ID")),
		RateLimitPerSecond:             getInt("RATE_LIMIT_PER_SECOND", 20),
		RateLimitBurst:                 getInt("RATE_LIMIT_BURST", 40),

		DatabaseURL:   getString("DATABASE_URL", "postgres://care_user:care_password@localhost:5438/care_db?sslmode=disable"),
		DBMaxConns:    int32(getInt("DB_MAX_CONNS", 20)),
		DBMinConns:    int32(getInt("DB_MIN_CONNS", 2)),
		DBMaxConnIdle: getDuration("DB_MAX_CONN_IDLE", 5*time.Minute),

		KafkaBrokers:             splitCSV(getString("KAFKA_BROKERS", "localhost:9092")),
		KafkaCareTopic:           getString("KAFKA_CARE_TOPIC", "care.events.v1"),
		OutboxPollInterval:       getDuration("OUTBOX_POLL_INTERVAL", 500*time.Millisecond),
		OutboxBatchSize:          getInt("OUTBOX_BATCH_SIZE", 50),
		SLAAlertPollInterval:     getDuration("SLA_ALERT_POLL_INTERVAL", 30*time.Second),
		SLANearBreachWindow:      getDuration("SLA_NEAR_BREACH_WINDOW", 30*time.Minute),
		SLAAlertBatchSize:        getInt("SLA_ALERT_BATCH_SIZE", 100),
		MediaCleanupPollInterval: getDuration("MEDIA_CLEANUP_POLL_INTERVAL", time.Minute),
		MediaCleanupBatchSize:    getInt("MEDIA_CLEANUP_BATCH_SIZE", 100),
		BusinessMetricsInterval:  getDuration("BUSINESS_METRICS_POLL_INTERVAL", 30*time.Second),

		S3Endpoint:         getString("S3_ENDPOINT", "localhost:9010"),
		S3PublicEndpoint:   getString("S3_PUBLIC_ENDPOINT", getString("S3_ENDPOINT", "localhost:9010")),
		S3AccessKey:        getString("S3_ACCESS_KEY", "carelocaladmin"),
		S3SecretKey:        getString("S3_SECRET_KEY", "carelocaladminsecret"),
		S3Bucket:           getString("S3_BUCKET", "care-private"),
		S3Region:           getString("S3_REGION", "us-east-1"),
		S3UseSSL:           getBool("S3_USE_SSL", false),
		S3AutoCreateBucket: getBool("S3_AUTO_CREATE_BUCKET", true),

		MediaUploadURLTTL:  getDuration("MEDIA_UPLOAD_URL_TTL", 15*time.Minute),
		MediaAccessURLTTL:  getDuration("MEDIA_ACCESS_URL_TTL", 10*time.Minute),
		MediaOrphanTTL:     getDuration("MEDIA_ORPHAN_TTL", 24*time.Hour),
		ScannerMode:        strings.ToLower(getString("SCANNER_MODE", "noop")),
		ClamAV:             scanner.ClamAVConfig{Network: getString("CLAMAV_NETWORK", "unix"), Address: strings.TrimSpace(os.Getenv("CLAMAV_ADDRESS")), AllowInsecureTCP: getBool("CLAMAV_ALLOW_INSECURE_TCP", false), Timeout: getDuration("CLAMAV_TIMEOUT", 45*time.Second)},
		TicketReopenWindow: getDuration("TICKET_REOPEN_WINDOW", 168*time.Hour),

		OTLPEndpoint:    os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		OTLPInsecure:    getBool("OTEL_EXPORTER_OTLP_INSECURE", true),
		OTelServiceName: getString("OTEL_SERVICE_NAME", "care-service"),
	}

	if cfg.production() {
		cfg.ClamAV.MaxSignatureAge = 72 * time.Hour
		if raw := strings.TrimSpace(os.Getenv("CLAMAV_MAX_SIGNATURE_AGE")); raw != "" {
			age, err := time.ParseDuration(raw)
			if err != nil || age <= 0 || age > 72*time.Hour {
				return cfg, errors.New("CLAMAV_MAX_SIGNATURE_AGE must be positive and at most 72h")
			}
			cfg.ClamAV.MaxSignatureAge = age
		}
	}
	if err := validateExaminationEvents(os.Getenv("CARE_RETURN_EXAMINATION_EVENTS_ENABLED"), os.Getenv("KAFKA_BROKERS")); err != nil {
		return cfg, err
	}
	if flag := os.Getenv("CARE_RETURN_DISPOSITION_EVENTS_ENABLED"); flag != "" && flag != "true" && flag != "false" {
		return cfg, errors.New("CARE_RETURN_DISPOSITION_EVENTS_ENABLED must be true or false")
	}
	if flag := os.Getenv("CARE_RETURN_DECISION_EVENTS_ENABLED"); flag != "" && flag != "true" && flag != "false" {
		return cfg, errors.New("CARE_RETURN_DECISION_EVENTS_ENABLED must be true or false")
	}
	if cfg.ReturnDispositionEventsEnabled {
		// A disposal can only be bound to a projected examination, so both must run.
		if os.Getenv("CARE_RETURN_EXAMINATION_EVENTS_ENABLED") != "true" {
			return cfg, errors.New("return disposal consumer requires CARE_RETURN_EXAMINATION_EVENTS_ENABLED=true")
		}
		if err := validateExaminationEvents("true", os.Getenv("KAFKA_BROKERS")); err != nil {
			return cfg, errors.New("return disposal consumer requires explicit valid KAFKA_BROKERS")
		}
	}
	return cfg, cfg.Validate()
}

func (c Config) production() bool {
	return strings.EqualFold(c.Environment, "production") || strings.EqualFold(c.Environment, "prod")
}

func (c Config) Validate() error {
	var validationErrors []error
	if v := os.Getenv("CARE_RETURN_EXAMINATION_READ_ENABLED"); v != "" && v != "true" && v != "false" {
		validationErrors = append(validationErrors, errors.New("CARE_RETURN_EXAMINATION_READ_ENABLED must be true or false"))
	}
	if c.ExchangeIntake && (!c.ReturnAdmissionsEnabled || !c.ReturnInspectionRequestsEnabled || !c.ReturnExaminationEventsEnabled || !c.ReturnPickupRecoveryEnabled || c.ShippingServiceBaseURL == "") {
		validationErrors = append(validationErrors, errors.New("exchange intake requires admissions, shipping, pickup recovery, inspections and examination events"))
	}
	if c.ReturnExaminationReadEnabled && c.OIDCIssuer == "" {
		validationErrors = append(validationErrors, errors.New("examination reads require employee OIDC"))
	}
	for _, name := range []string{"CARE_RETURN_CUSTODY_READ_ENABLED", "CARE_RETURN_INSPECTION_REQUESTS_ENABLED", "CARE_INVENTORY_INSPECTION_ALLOW_INSECURE_HTTP"} {
		if v := os.Getenv(name); v != "" && v != "true" && v != "false" {
			validationErrors = append(validationErrors, fmt.Errorf("%s must be true or false", name))
		}
	}
	if c.ReturnCustodyReadEnabled || c.ReturnInspectionRequestsEnabled || c.InventoryInspectionOrigin != "" || c.InventoryInspectionToken != "" {
		if _, err := inspection.NewClient(c.InventoryInspectionOrigin, c.InventoryInspectionToken, c.InventoryInspectionAllowHTTP, nil); err != nil {
			validationErrors = append(validationErrors, err)
		}
	}
	if (c.ReturnCustodyReadEnabled || c.ReturnInspectionRequestsEnabled) && (c.OIDCIssuer == "" || c.InventoryInspectionToken == c.InternalToken || c.InventoryInspectionToken == c.OrderInternalToken || c.InventoryInspectionToken == c.OrderAdmissionToken || c.InventoryInspectionToken == c.ShippingInternalToken) {
		validationErrors = append(validationErrors, errors.New("inspection requests require employee OIDC and a separate Inventory credential"))
	}
	if flag := os.Getenv("CARE_CUSTOMER_RETURN_CREATE_ENABLED"); flag != "" && flag != "true" && flag != "false" {
		validationErrors = append(validationErrors, errors.New("CARE_CUSTOMER_RETURN_CREATE_ENABLED must be true or false"))
	}
	if c.CustomerReturnCreateEnabled && (!c.ReturnAdmissionsEnabled || !c.CustomerIntakeHistoryEnabled || c.OIDCIssuer == "" || os.Getenv("CARE_RETURN_INTAKE_CANCELLATIONS_ENABLED") != "true" || os.Getenv("CARE_RETURN_CANCELLATION_PROOFS_ENABLED") != "true") {
		validationErrors = append(validationErrors, errors.New("Customer Return create requires admission, local history, staff OIDC, intake recovery and cancellation proofs"))
	}
	if value := os.Getenv("CARE_CUSTOMER_INTAKE_HISTORY_ENABLED"); value != "" && value != "true" && value != "false" {
		validationErrors = append(validationErrors, errors.New("CARE_CUSTOMER_INTAKE_HISTORY_ENABLED must be true or false"))
	}
	if value := os.Getenv("CARE_RETURN_INTAKE_OPTIONS_ENABLED"); value != "" && value != "true" && value != "false" {
		validationErrors = append(validationErrors, errors.New("CARE_RETURN_INTAKE_OPTIONS_ENABLED must be true or false"))
	}
	if c.ReturnIntakeOptionsEnabled && (c.OrderServiceBaseURL == "" || len(c.OrderInternalToken) < 32) {
		validationErrors = append(validationErrors, errors.New("Return intake options require Order origin and reader credential of at least 32 bytes"))
	}
	if value := os.Getenv("CARE_RETURN_PICKUP_OPERATIONS_ENABLED"); value != "" && value != "true" && value != "false" {
		validationErrors = append(validationErrors, errors.New("CARE_RETURN_PICKUP_OPERATIONS_ENABLED must be true or false"))
	}
	if c.ReturnPickupOperationsEnabled && (!c.ReturnPickupRecoveryEnabled || c.OIDCIssuer == "") {
		validationErrors = append(validationErrors, errors.New("Return pickup operations require OIDC and enabled pickup recovery"))
	}
	if value := os.Getenv("CARE_RETURN_PICKUP_RECOVERY_ENABLED"); value != "" && value != "true" && value != "false" {
		validationErrors = append(validationErrors, errors.New("CARE_RETURN_PICKUP_RECOVERY_ENABLED must be true or false"))
	}
	if c.ReturnPickupRecoveryEnabled && (c.ShippingServiceBaseURL == "" || len(c.ShippingInternalToken) < 32) {
		validationErrors = append(validationErrors, errors.New("Return pickup recovery requires a Shipping origin and credential of at least 32 bytes"))
	}
	if strings.TrimSpace(c.InternalToken) == "" {
		validationErrors = append(validationErrors, errors.New("CARE_INTERNAL_TOKEN is required"))
	}
	if (c.OrderServiceBaseURL == "") != (c.OrderInternalToken == "") {
		validationErrors = append(validationErrors, errors.New("CARE_ORDER_SERVICE_BASE_URL and CARE_ORDER_INTERNAL_TOKEN must be configured together"))
	}
	if c.ReturnAdmissionsEnabled && (c.OrderServiceBaseURL == "" || len(c.OrderAdmissionToken) < 32 || c.OrderAdmissionToken == strings.TrimSpace(c.InternalToken) || c.OrderAdmissionToken == c.OrderInternalToken || c.OrderAdmissionToken == strings.TrimSpace(os.Getenv("CARE_ORDER_HOLD_READER_TOKEN")) || c.OrderAdmissionToken == strings.TrimSpace(os.Getenv("CARE_ORDER_OWNERSHIP_TOKEN"))) {
		validationErrors = append(validationErrors, errors.New("Care Return admission requires an Order origin and a separate writer credential of at least 32 bytes"))
	}
	if c.RefundRequestsEnabled {
		for _, other := range []string{c.InternalToken, c.OrderInternalToken, c.OrderAdmissionToken, os.Getenv("CARE_ORDER_HOLD_READER_TOKEN"), os.Getenv("CARE_ORDER_OWNERSHIP_TOKEN"), os.Getenv("CARE_ORDER_CANCELLATION_READER_TOKEN"), os.Getenv("CARE_ORDER_CANCELLATION_COMMAND_TOKEN")} {
			if strings.TrimSpace(other) == c.OrderRefundToken {
				c.OrderRefundToken = ""
			}
		}
		if c.OrderServiceBaseURL == "" || len(c.OrderRefundToken) < 32 {
			validationErrors = append(validationErrors, errors.New("Care refund requests require an Order origin and a separate credential of at least 32 bytes"))
		}
	}
	if value := strings.TrimSpace(os.Getenv("CARE_RETURN_ADMISSIONS_ENABLED")); value != "" && value != "true" && value != "false" {
		validationErrors = append(validationErrors, errors.New("CARE_RETURN_ADMISSIONS_ENABLED must be true or false"))
	}
	if (c.ShippingServiceBaseURL == "") != (c.ShippingInternalToken == "") {
		validationErrors = append(validationErrors, errors.New("CARE_SHIPPING_SERVICE_BASE_URL and CARE_SHIPPING_INTERNAL_TOKEN must be configured together"))
	}
	if c.RateLimitPerSecond < 1 || c.RateLimitBurst < 1 {
		validationErrors = append(validationErrors, errors.New("rate limit and burst must be positive"))
	}
	if strings.TrimSpace(c.DatabaseURL) == "" {
		validationErrors = append(validationErrors, errors.New("DATABASE_URL is required"))
	}
	if c.DBMaxConns < 1 || c.DBMinConns < 0 || c.DBMinConns > c.DBMaxConns {
		validationErrors = append(validationErrors, errors.New("invalid PostgreSQL pool size"))
	}
	if len(c.KafkaBrokers) == 0 || c.KafkaCareTopic == "" {
		validationErrors = append(validationErrors, errors.New("Kafka broker and care topic are required"))
	}
	if c.OutboxPollInterval <= 0 || c.OutboxBatchSize < 1 {
		validationErrors = append(validationErrors, errors.New("outbox poll interval and batch size must be positive"))
	}
	if c.SLAAlertPollInterval <= 0 || c.SLANearBreachWindow <= 0 || c.SLAAlertBatchSize < 1 {
		validationErrors = append(validationErrors, errors.New("SLA alert poll interval, near-breach window, and batch size must be positive"))
	}
	if c.MediaCleanupPollInterval <= 0 || c.MediaCleanupBatchSize < 1 {
		validationErrors = append(validationErrors, errors.New("media cleanup poll interval and batch size must be positive"))
	}
	if c.BusinessMetricsInterval <= 0 {
		validationErrors = append(validationErrors, errors.New("BUSINESS_METRICS_POLL_INTERVAL must be positive"))
	}
	if c.S3Endpoint == "" || c.S3PublicEndpoint == "" || c.S3AccessKey == "" || c.S3SecretKey == "" || c.S3Bucket == "" {
		validationErrors = append(validationErrors, errors.New("S3 internal/public endpoints, credentials, and bucket are required"))
	}
	if c.MediaUploadURLTTL <= 0 || c.MediaAccessURLTTL <= 0 || c.MediaOrphanTTL <= 0 {
		validationErrors = append(validationErrors, errors.New("media TTL values must be positive"))
	}
	if c.TicketReopenWindow <= 0 {
		validationErrors = append(validationErrors, errors.New("TICKET_REOPEN_WINDOW must be positive"))
	}
	if c.ScannerMode != "noop" && c.ScannerMode != "clamav" {
		validationErrors = append(validationErrors, fmt.Errorf("unsupported SCANNER_MODE %q", c.ScannerMode))
	}
	if c.ScannerMode == "clamav" {
		validationErrors = append(validationErrors, c.ClamAV.Validate())
	}
	if c.production() {
		// Staff ticket/return routes are always mounted and Identity relays the
		// employee JWT to them. Without an issuer there is no staff
		// authenticator and every relayed request fails, which used to surface
		// as a misleading 401 "session expired" for valid ADMIN sessions.
		// Fail startup instead so the missing env is fixed at deploy time.
		if c.OIDCIssuer == "" {
			validationErrors = append(validationErrors, errors.New("CARE_OIDC_ISSUER is required in production for staff ticket/return authentication"))
		}
		if c.ScannerMode == "noop" {
			validationErrors = append(validationErrors, errors.New("SCANNER_MODE=noop is forbidden in production"))
		}
		if c.ClamAV.MaxSignatureAge <= 0 || c.ClamAV.MaxSignatureAge > 72*time.Hour {
			validationErrors = append(validationErrors, errors.New("production requires a bounded ClamAV signature age"))
		}
		if len(strings.TrimSpace(c.InternalToken)) < 32 || strings.TrimSpace(c.InternalToken) != c.InternalToken {
			validationErrors = append(validationErrors, errors.New("CARE_INTERNAL_TOKEN requires at least 32 bytes without surrounding whitespace"))
		}
		for _, name := range []string{"DATABASE_URL", "KAFKA_BROKERS", "S3_ENDPOINT", "S3_PUBLIC_ENDPOINT", "S3_BUCKET", "S3_ACCESS_KEY", "S3_SECRET_KEY"} {
			if strings.TrimSpace(os.Getenv(name)) == "" {
				validationErrors = append(validationErrors, fmt.Errorf("%s must be explicit in production", name))
			}
		}
		if c.S3AccessKey == "carelocaladmin" || c.S3SecretKey == "carelocaladminsecret" || c.S3AccessKey == "minioadmin" || c.S3SecretKey == "minioadmin" {
			validationErrors = append(validationErrors, errors.New("production forbids default S3 credentials"))
		}
		if !c.S3UseSSL || c.S3AutoCreateBucket {
			validationErrors = append(validationErrors, errors.New("production requires S3_USE_SSL=true and S3_AUTO_CREATE_BUCKET=false"))
		}
	}
	return errors.Join(validationErrors...)
}

func getString(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func getInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getDuration(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}
