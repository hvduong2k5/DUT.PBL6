package app

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/order-service/internal/careprovider"
	"github.com/omamx/order-service/internal/catalogprovider"
	"github.com/omamx/order-service/internal/domain"
	"github.com/omamx/order-service/internal/fulfillmentprovider"
	"github.com/omamx/order-service/internal/loyalty"
	"github.com/omamx/order-service/internal/mediaprovider"
	"github.com/omamx/order-service/internal/persistence"
	"github.com/omamx/order-service/internal/promotionprovider"
	"github.com/omamx/order-service/internal/sepay"
	"github.com/omamx/order-service/internal/shippingprovider"
	"github.com/omamx/order-service/internal/traceabilityprovider"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Config struct {
	KafkaTLS                                                                                                                     *tls.Config
	CODPolicyReference                                                                                                           string
	GuestTrustedProxyCIDRs                                                                                                       []string
	GuestSessionIssuanceEnabled                                                                                                  bool
	GuestSessionSecret                                                                                                           string
	GuestIssuancePerHour                                                                                                         int
	GuestCartMutationEnabled, GuestCODCheckoutEnabled, GuestVietQRCheckoutEnabled, GuestCartMergeEnabled                         bool
	IdentityURL                                                                                                                  string
	CatalogURL, CatalogWarehouse, CatalogShippingCarrier, CatalogShippingService, CatalogShippingPolicy                          string
	CatalogGRPC, CatalogToken, CatalogTokenFile, CatalogCAFile, CatalogServerName                                                string
	MediaGRPC, MediaToken, MediaCAFile, MediaServerName                                                                          string
	CatalogAllowLocalInsecure                                                                                                    bool
	AuthMode, OIDCIssuer, OIDCAudience, OIDCJWKSURL                                                                              string
	OIDCAllowLocalHTTP                                                                                                           bool
	SourceTopic                                                                                                                  string
	ProfileToken                                                                                                                 string
	ConsumerGroup                                                                                                                string
	RedisDB                                                                                                                      int
	DB, Redis, Dependencies, Profile, InternalToken, JWTSecret, EncryptionKey, CallbackSecret, Receiver, Kafka, HTTP, GRPC, Mode string
	Poll                                                                                                                         time.Duration
	AutoComplete, ShippingOwnsPackingHandoff                                                                                     bool
}

func LoadConfig() (Config, error) {
	c := Config{SourceTopic: os.Getenv("ORDER_SOURCE_TOPIC"), ConsumerGroup: os.Getenv("ORDER_CONSUMER_GROUP"), ProfileToken: os.Getenv("PROFILE_INTERNAL_TOKEN"), DB: os.Getenv("DATABASE_URL"), Redis: os.Getenv("REDIS_ADDR"), Dependencies: os.Getenv("DEPENDENCY_URL"), Profile: os.Getenv("PROFILE_URL"), InternalToken: os.Getenv("ORDER_INTERNAL_TOKEN"), JWTSecret: os.Getenv("ORDER_JWT_SECRET"), EncryptionKey: os.Getenv("ORDER_ENCRYPTION_KEY"), CallbackSecret: os.Getenv("CALLBACK_SECRET"), Receiver: os.Getenv("PAYMENT_RECEIVER"), Kafka: os.Getenv("KAFKA_BROKERS"), HTTP: os.Getenv("HTTP_ADDR"), GRPC: os.Getenv("GRPC_ADDR"), Mode: os.Getenv("APP_MODE"), Poll: 100 * time.Millisecond, AutoComplete: os.Getenv("ENABLE_AUTO_COMPLETE") == "true"}
	brokerTLS, err := loadKafkaTLS()
	if err != nil {
		return c, err
	}
	if brokerTLS != nil && c.Kafka == "" {
		return c, errors.New("Kafka TLS requires KAFKA_BROKERS")
	}
	c.KafkaTLS = brokerTLS
	c.ShippingOwnsPackingHandoff = os.Getenv("ORDER_SHIPPING_OWNS_PACKING_HANDOFF") == "true"
	c.IdentityURL = os.Getenv("IDENTITY_URL")
	c.CatalogURL = os.Getenv("ORDER_CATALOG_URL")
	c.CatalogGRPC = os.Getenv("ORDER_CATALOG_GRPC")
	c.CatalogToken = os.Getenv("ORDER_CATALOG_TOKEN")
	c.CatalogTokenFile = os.Getenv("ORDER_CATALOG_TOKEN_FILE")
	c.CatalogCAFile = os.Getenv("ORDER_CATALOG_CA_FILE")
	c.CatalogServerName = os.Getenv("ORDER_CATALOG_SERVER_NAME")
	c.CatalogAllowLocalInsecure = os.Getenv("ORDER_CATALOG_ALLOW_LOCAL_INSECURE") == "true"
	c.MediaGRPC = os.Getenv("ORDER_MEDIA_GRPC")
	c.MediaToken = os.Getenv("ORDER_MEDIA_TOKEN")
	c.MediaCAFile = os.Getenv("ORDER_MEDIA_CA_FILE")
	c.MediaServerName = os.Getenv("ORDER_MEDIA_SERVER_NAME")
	c.CODPolicyReference = os.Getenv("ORDER_COD_POLICY_REFERENCE")
	c.CatalogWarehouse = os.Getenv("ORDER_WAREHOUSE_ID")
	c.CatalogShippingCarrier = os.Getenv("ORDER_QUOTE_CARRIER_CODE")
	c.CatalogShippingService = os.Getenv("ORDER_QUOTE_SERVICE_CODE")
	c.CatalogShippingPolicy = os.Getenv("ORDER_QUOTE_POLICY_VERSION")
	c.AuthMode = os.Getenv("ORDER_AUTH_MODE")
	c.GuestSessionIssuanceEnabled = os.Getenv("GUEST_SESSION_ISSUANCE_ENABLED") == "true"
	c.GuestSessionSecret = os.Getenv("GUEST_SESSION_SECRET")
	if raw := os.Getenv("GUEST_TRUSTED_PROXY_CIDRS"); raw != "" {
		for _, cidr := range strings.Split(raw, ",") {
			cidr = strings.TrimSpace(cidr)
			if _, _, err := net.ParseCIDR(cidr); err != nil {
				return c, errors.New("invalid GUEST_TRUSTED_PROXY_CIDRS")
			}
			c.GuestTrustedProxyCIDRs = append(c.GuestTrustedProxyCIDRs, cidr)
		}
	}
	c.GuestIssuancePerHour = 10
	if raw := os.Getenv("GUEST_SESSION_ISSUANCE_PER_IP_HOUR"); raw != "" {
		var err error
		c.GuestIssuancePerHour, err = strconv.Atoi(raw)
		if err != nil || c.GuestIssuancePerHour < 1 {
			return c, errors.New("invalid GUEST_SESSION_ISSUANCE_PER_IP_HOUR")
		}
	}
	c.GuestCartMutationEnabled = os.Getenv("GUEST_CART_MUTATION_ENABLED") == "true"
	c.GuestCODCheckoutEnabled = os.Getenv("GUEST_COD_CHECKOUT_ENABLED") == "true"
	c.GuestVietQRCheckoutEnabled = os.Getenv("GUEST_VIETQR_CHECKOUT_ENABLED") == "true"
	c.GuestCartMergeEnabled = os.Getenv("GUEST_CART_MERGE_ENABLED") == "true"
	if c.AuthMode == "keycloak" && (c.GuestSessionIssuanceEnabled || c.GuestCartMutationEnabled || c.GuestCODCheckoutEnabled || c.GuestVietQRCheckoutEnabled || c.GuestCartMergeEnabled) && (len(c.GuestSessionSecret) < 32 || c.GuestSessionSecret == c.JWTSecret) {
		return c, errors.New("guest features require a dedicated GUEST_SESSION_SECRET of at least 32 bytes")
	}
	c.OIDCIssuer = os.Getenv("ORDER_OIDC_ISSUER")
	c.OIDCAudience = os.Getenv("ORDER_OIDC_AUDIENCE")
	c.OIDCJWKSURL = os.Getenv("ORDER_OIDC_JWKS_URL")
	c.OIDCAllowLocalHTTP = os.Getenv("ORDER_OIDC_ALLOW_LOCAL_HTTP") == "true"
	if _, err := NewCustomerIdentity(c); err != nil {
		return c, err
	}
	if c.HTTP == "" {
		c.HTTP = ":8004"
	}
	if c.GRPC == "" {
		c.GRPC = ":9004"
	}
	if c.Mode != "sandbox" {
		return c, errors.New("only sandbox adapters are implemented; production startup refused")
	}
	if c.Profile != "" && len(c.ProfileToken) < 16 {
		return c, errors.New("PROFILE_INTERNAL_TOKEN required for the real Profile adapter")
	}
	if c.DB == "" || c.Redis == "" || c.Dependencies == "" || len(c.InternalToken) < 16 || len(c.JWTSecret) < 32 || len(c.CallbackSecret) < 32 || c.Receiver == "" {
		return c, errors.New("missing required configuration")
	}
	return c, nil
}

type Service struct {
	Traceability         *traceabilityprovider.Adapter
	CareHolds            *careprovider.HoldClient
	Promotion            *promotionprovider.Adapter
	GuestStore           *persistence.Payment
	Catalog              *catalogprovider.Adapter
	Media                *mediaprovider.Adapter
	Fulfillment          *fulfillmentprovider.Adapter
	Shipping             *shippingprovider.Adapter
	Identity             *CustomerIdentity
	CoreCheckout         *persistence.CheckoutRuntime
	PaymentVault         persistence.EvidenceVault
	PaymentEvidenceHosts []string
	PaymentCases         persistence.CaseAuthority
	PaymentApproval      persistence.ApprovalReader
	PaymentEvidence      persistence.EvidenceAuthority
	PaymentClose         func() error
	Payment              *persistence.Payment
	PaymentReader        sepay.Reader
	PaymentInventory     persistence.PaymentInventory
	DB                   *pgxpool.Pool
	Loyalty              *loyalty.Publisher
	Redis                *redis.Client
	C                    Config
	Client               *http.Client
	AEAD                 cipher.AEAD
	Writer               *kafka.Writer
	workerID             string
	register             *prometheus.Registry
	Metrics              *prometheus.HistogramVec
	stop                 sync.WaitGroup
}

func New(ctx context.Context, c Config) (*Service, error) {
	if c.AuthMode == "keycloak" && c.IdentityURL == "" {
		return nil, errors.New("IDENTITY_URL is required for account persona verification")
	}
	if c.Mode != "sandbox" {
		return nil, errors.New("production adapter set is not implemented")
	}
	identity, e := NewCustomerIdentity(c)
	if e != nil {
		return nil, e
	}
	key, e := base64.StdEncoding.DecodeString(c.EncryptionKey)
	if e != nil || len(key) != 32 {
		return nil, errors.New("ORDER_ENCRYPTION_KEY must be base64 32 bytes")
	}
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	a, e := cipher.NewGCM(b)
	if e != nil {
		return nil, e
	}
	db, e := pgxpool.New(ctx, c.DB)
	if e != nil {
		return nil, e
	}
	if e = db.Ping(ctx); e != nil {
		db.Close()
		return nil, e
	}
	s := &Service{DB: db, Redis: redis.NewClient(&redis.Options{Addr: c.Redis, DB: c.RedisDB}), C: c, Client: &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, AEAD: a, workerID: uuid.NewString(), register: prometheus.NewRegistry()}
	s.Metrics = prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "order_latency_seconds", Help: "Measured latency by phase/outcome", Buckets: []float64{.005, .01, .05, .1, .2, .3, .5, 1, 2, 5, 15, 60, 300, 900}}, []string{"phase", "outcome"})
	s.register.MustRegister(s.Metrics, &backlogCollector{S: s, Age: prometheus.NewDesc("order_backlog_oldest_seconds", "Oldest pending obligation age", []string{"phase"}, nil), Count: prometheus.NewDesc("order_backlog_count", "Pending obligations", []string{"phase"}, nil)})
	s.Identity = identity
	if c.AuthMode == "keycloak" && len(c.GuestSessionSecret) >= 32 {
		cipher, err := persistence.NewCipher("core-v1", map[string][]byte{"core-v1": key})
		if err != nil {
			db.Close()
			return nil, err
		}
		store, err := persistence.NewStore(db, cipher, []byte(c.CallbackSecret))
		if err != nil {
			db.Close()
			return nil, err
		}
		// Reuse session persistence without enabling any SePay workers/config.
		s.GuestStore = &persistence.Payment{Store: store}
	}
	if c.Kafka != "" {
		s.Writer = c.newKafkaWriter()
	}
	if e = s.EnableCatalogFromEnv(ctx); e != nil {
		s.Close()
		return nil, e
	}
	if e = s.EnableMediaFromEnv(); e != nil {
		s.Close()
		return nil, e
	}
	return s, nil
}
func (s *Service) Close() {
	s.stop.Wait()
	if s.PaymentClose != nil {
		_ = s.PaymentClose()
	}
	if s.Writer != nil {
		_ = s.Writer.Close()
		if transport, ok := s.Writer.Transport.(*kafka.Transport); ok {
			transport.CloseIdleConnections()
		}
	}
	_ = s.Redis.Close()
	s.DB.Close()
}
func (s *Service) Seal(v any) ([]byte, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	nonce := make([]byte, s.AEAD.NonceSize())
	if _, e = rand.Read(nonce); e != nil {
		return nil, e
	}
	return s.AEAD.Seal(nonce, nonce, b, []byte("order-v3.1")), nil
}
func (s *Service) Open(b []byte, v any) error {
	n := s.AEAD.NonceSize()
	if len(b) < n {
		return errors.New("invalid ciphertext")
	}
	data, e := s.AEAD.Open(nil, b[:n], b[n:], []byte("order-v3.1"))
	if e != nil {
		return e
	}
	return json.Unmarshal(data, v)
}
func (s *Service) Call(ctx context.Context, method, path string, in, out any) error {
	if (s.Catalog != nil || s.C.CatalogURL != "") && path == "/shipping/quote" && method == "POST" {
		return s.catalogShippingValidation(ctx, in, out)
	}
	if method == "POST" && path == "/catalog/validate" {
		if s.Catalog != nil || s.C.CatalogURL != "" {
			return normalizeCatalogValidationError(s.catalogValidation(ctx, in, out))
		}
		return normalizeCatalogValidationError(s.callURL(ctx, s.C.Dependencies, method, path, in, out))
	}
	return s.callURL(ctx, s.C.Dependencies, method, path, in, out)
}
func (s *Service) callURL(ctx context.Context, base, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, e := json.Marshal(in)
		if e != nil {
			return e
		}
		body = bytes.NewReader(b)
	}
	r, e := http.NewRequestWithContext(ctx, method, base+path, body)
	if e != nil {
		return e
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Internal-Token", s.C.InternalToken)
	resp, e := s.Client.Do(r)
	if e != nil {
		return domain.E("DEPENDENCY_UNKNOWN", 503)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var d struct {
			Code string `json:"code"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&d)
		if d.Code == "" {
			d.Code = "DEPENDENCY_UNKNOWN"
		}
		return domain.E(d.Code, resp.StatusCode)
	}
	if out != nil {
		raw, e := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
		if e != nil || len(raw) > 1<<20 || sepay.Decode(raw, out) != nil {
			return domain.E("DEPENDENCY_INVALID_RESPONSE", 503)
		}
		return nil
	}
	return nil
}
func (s *Service) ErrorCode(err error) (string, int) {
	var d *domain.Error
	if errors.As(err, &d) {
		return d.Code, d.HTTP
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "NOT_FOUND", 404
	}
	return "INTERNAL_ERROR", 500
}
func (s *Service) Resolve(ctx context.Context, p domain.Principal) (domain.Principal, error) {
	// Guests have no Profile identity. Transport authorizes each guest route
	// before entering application code; customer-only functions still reject it.
	if p.PrincipalKind() == domain.Guest {
		return p, nil
	}
	if s.C.AuthMode == "keycloak" && s.C.Profile == "" {
		return p, domain.E("IDENTITY_RESOLUTION_UNAVAILABLE", 503)
	}
	if p.Role == "GUEST" || p.Staff() {
		return p, nil
	}
	if p.Role != "CUSTOMER" {
		return p, domain.E("PERMISSION_DENIED", 403)
	}
	if s.C.Profile != "" {
		r, e := http.NewRequestWithContext(ctx, "GET", s.C.Profile+"/api/v1/profile", nil)
		if e != nil {
			return p, e
		}
		r.Header.Set("X-Internal-Token", s.C.ProfileToken)
		r.Header.Set("X-User-ID", p.ID)
		r.Header.Set("X-User-Role", "CUSTOMER")
		resp, e := s.Client.Do(r)
		if e != nil {
			return p, domain.E("IDENTITY_RESOLUTION_UNAVAILABLE", 503)
		}
		defer resp.Body.Close()
		if resp.StatusCode == 403 || resp.StatusCode == 404 {
			return p, domain.E("CUSTOMER_FORBIDDEN", 403)
		}
		if resp.StatusCode != 200 {
			return p, domain.E("IDENTITY_RESOLUTION_UNAVAILABLE", 503)
		}
		var v struct {
			ID     string `json:"id"`
			UserID string `json:"user_id"`
			Status string `json:"status"`
		}
		if e = json.NewDecoder(resp.Body).Decode(&v); e != nil || v.UserID != p.ID {
			return p, domain.E("IDENTITY_RESOLUTION_UNAVAILABLE", 503)
		}
		if s.C.AuthMode == "keycloak" && v.Status != "ACTIVE" {
			return p, domain.E("CUSTOMER_VERIFICATION_REQUIRED", 403)
		}
		p.CustomerID = v.ID
	} else {
		var v struct {
			CustomerID string `json:"customer_id"`
		}
		if e := s.Call(ctx, "GET", "/profile/"+p.ID, nil, &v); e != nil {
			return p, e
		}
		p.CustomerID = v.CustomerID
	}
	if _, e := uuid.Parse(p.CustomerID); e != nil {
		return p, domain.E("IDENTITY_RESOLUTION_UNAVAILABLE", 503)
	}
	return p, nil
}
func (s *Service) Audit(ctx context.Context, tx pgx.Tx, orderID, actor, action string, details any) error {
	if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(440031)"); e != nil {
		return e
	}
	var prev string
	e := tx.QueryRow(ctx, "SELECT hash FROM audit_records ORDER BY sequence DESC LIMIT 1").Scan(&prev)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	id := uuid.NewString()
	b, e := json.Marshal(details)
	if e != nil {
		return e
	}
	mac := hmac.New(sha256.New, []byte(s.C.CallbackSecret))
	fmt.Fprintf(mac, "%s|%s|%s|%s|%s|%s", prev, id, orderID, actor, action, b)
	_, e = tx.Exec(ctx, "INSERT INTO audit_records(id,order_id,actor,action,details,prev_hash,hash) VALUES($1,NULLIF($2,'')::uuid,$3,$4,$5,$6,$7)", id, orderID, actor, action, b, prev, hex.EncodeToString(mac.Sum(nil)))
	if e != nil {
		return e
	}
	return s.emitAuditEvent(ctx, tx, uuid.MustParse(id), orderID, actor, action, b, time.Now().UTC())
}
func (s *Service) Emit(ctx context.Context, tx pgx.Tx, id, aggregate string, version int64, ordinal int, kind, status, payment, stock string, generation int64) error {
	eid := uuid.NewString()
	event := map[string]any{"specversion": "1.0", "id": eid, "source": "https://omama.vn/services/order-service", "type": "vn.omama.order." + kind + ".v2", "subject": strings.ToLower(aggregate) + ":" + id, "time": time.Now().UTC().Format(time.RFC3339Nano), "datacontenttype": "application/json", "data": map[string]any{"aggregate_id": id, "version": version, "status": status, "payment_status": payment, "stock_status": stock, "ready_generation": generation}}
	b, e := json.Marshal(event)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, "INSERT INTO outbox(id,aggregate_id,aggregate_type,version,ordinal,event_type,payload) VALUES($1,$2,$3,$4,$5,$6,$7)", eid, id, aggregate, version, ordinal, event["type"], b)
	return e
}

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }
