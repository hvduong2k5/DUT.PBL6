package httpapi

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/omamx/promotion-service/internal/repository/postgres"
)

const (
	PermissionPromotionView   = "PROMOTION_VIEW"
	PermissionPromotionManage = "PROMOTION_MANAGE"
)

const (
	// SUPER_ADMIN tokens carry every catalogue permission (73+ grants today),
	// so both caps must leave room for a full grant list in one token.
	maxStaffJWTLength        = 16384
	maxStaffPermissionGrants = 512

	staffJWKSCacheTTL        = 5 * time.Minute
	staffJWKSRefreshInterval = 15 * time.Second
	staffJWKSFetchTimeout    = 3 * time.Second
	maxStaffJWKSBytes        = 1 << 20
	maxStaffJWKSKeys         = 100
)

// StaffJWTAuth verifies Identity/Keycloak RS256 employee tokens. A static PEM
// key (Key) takes precedence; without one, signing keys are fetched from the
// JWKS endpoint (JWKSURL, or derived from Issuer) and selected by kid.
type StaffJWTAuth struct {
	Key      *rsa.PublicKey
	Issuer   string
	Audience string
	JWKSURL  string

	// jwks is the shared JWKS cache; a pointer so copies of StaffJWTAuth
	// (one per route) share a single cache and refresh throttle.
	jwks *staffJWKS
}

// NewStaffJWTAuth builds the verifier used by the server. When key is nil and
// jwksURL is empty, the JWKS endpoint is derived from issuer as
// issuer + "/protocol/openid-connect/certs" (the Keycloak realm layout), so
// OIDC deployments only need to configure the issuer.
func NewStaffJWTAuth(key *rsa.PublicKey, issuer, audience, jwksURL string) StaffJWTAuth {
	auth := StaffJWTAuth{
		Key:      key,
		Issuer:   strings.TrimSpace(issuer),
		Audience: strings.TrimSpace(audience),
		JWKSURL:  strings.TrimSpace(jwksURL),
	}
	if auth.Key == nil {
		if endpoint := auth.resolvedJWKSURL(); endpoint != "" {
			auth.jwks = newStaffJWKS(endpoint)
		}
	}
	return auth
}

// resolvedJWKSURL returns the explicit JWKS URL, or the one derived from the
// issuer. It returns "" when neither yields a usable http(s) URL, which the
// middleware treats as unconfigured (503) rather than fetching a bad target.
func (a StaffJWTAuth) resolvedJWKSURL() string {
	if explicit := strings.TrimSpace(a.JWKSURL); explicit != "" {
		if validStaffJWKSURL(explicit) {
			return explicit
		}
		return ""
	}
	issuer := strings.TrimSpace(a.Issuer)
	if issuer == "" {
		return ""
	}
	derived := strings.TrimRight(issuer, "/") + "/protocol/openid-connect/certs"
	if !validStaffJWKSURL(derived) {
		return ""
	}
	return derived
}

func validStaffJWKSURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
		return false
	}
	return parsed.Scheme == "https" || parsed.Scheme == "http"
}

func (a StaffJWTAuth) configured() bool {
	if strings.TrimSpace(a.Issuer) == "" || strings.TrimSpace(a.Audience) == "" {
		return false
	}
	return a.Key != nil || a.jwks != nil || a.resolvedJWKSURL() != ""
}

type staffClaims struct {
	UserID           string          `json:"user_id"`
	PrincipalType    string          `json:"principal_type"`
	Service          string          `json:"service"`
	PermissionGrants []string        `json:"permission_grants"`
	Issuer           string          `json:"iss"`
	Subject          string          `json:"sub"`
	Audience         json.RawMessage `json:"aud"`
	IssuedAt         *int64          `json:"iat"`
	ExpiresAt        *int64          `json:"exp"`
	NotBefore        *int64          `json:"nbf"`
}

type jwtHeader struct {
	Algorithm string `json:"alg"`
	KeyID     string `json:"kid"`
}

var errInvalidStaffJWT = errors.New("invalid staff JWT")

type staffActorContextKey struct{}

var (
	staffUUIDPattern       = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89aAbB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)
	staffPermissionPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.:-]{0,159}$`)
)

func (a StaffJWTAuth) Require(permission string) func(http.Handler) http.Handler {
	// Struct-literal callers may not have gone through NewStaffJWTAuth; build
	// the JWKS cache once here (route registration) so requests share it.
	if a.Key == nil && a.jwks == nil {
		if endpoint := a.resolvedJWKSURL(); endpoint != "" {
			a.jwks = newStaffJWKS(endpoint)
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !a.configured() {
				writeError(w, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "staff JWT verification is not configured")
				return
			}
			header := r.Header.Get("Authorization")
			if len(header) > maxStaffJWTLength+len("Bearer ") {
				writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "a valid employee bearer token is required")
				return
			}
			parts := strings.Fields(header)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "a valid employee bearer token is required")
				return
			}
			claims, err := verifyStaffJWT(r.Context(), parts[1], a, time.Now())
			if err != nil || claims.Subject == "" || !staffUUIDPattern.MatchString(claims.UserID) || claims.Service != "" {
				writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "a valid employee bearer token is required")
				return
			}
			if claims.PrincipalType != "EMPLOYEE" || claims.PermissionGrants == nil {
				writeError(w, http.StatusForbidden, "EMPLOYEE_REQUIRED", "employee identity is required")
				return
			}
			if len(claims.PermissionGrants) > maxStaffPermissionGrants {
				writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "employee authorization claims are invalid")
				return
			}
			allowed, validGrants := hasGlobalGrant(claims.PermissionGrants, permission)
			if !validGrants {
				writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "employee authorization claims are invalid")
				return
			}
			if !allowed {
				writeError(w, http.StatusForbidden, "FORBIDDEN", "required promotion permission and scope are missing")
				return
			}
			actor := postgres.CouponActor{ID: claims.UserID, Role: "EMPLOYEE"}
			ctx := context.WithValue(r.Context(), staffActorContextKey{}, actor)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func verifyStaffJWT(ctx context.Context, raw string, auth StaffJWTAuth, now time.Time) (*staffClaims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || len(raw) > maxStaffJWTLength {
		return nil, errInvalidStaffJWT
	}
	headerBytes, err := base64.RawURLEncoding.Strict().DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	var header jwtHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil || header.Algorithm != "RS256" {
		return nil, errInvalidStaffJWT
	}
	key, err := auth.verificationKey(ctx, header.KeyID)
	if err != nil {
		return nil, err
	}
	signature, err := base64.RawURLEncoding.Strict().DecodeString(parts[2])
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature); err != nil {
		return nil, err
	}
	payload, err := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	claims := &staffClaims{}
	if err := json.Unmarshal(payload, claims); err != nil {
		return nil, err
	}
	nowUnix := now.Unix()
	const leeway = int64(5)
	if claims.Issuer != auth.Issuer || claims.IssuedAt == nil || claims.ExpiresAt == nil || claims.Subject == "" ||
		!audienceContains(claims.Audience, auth.Audience) || *claims.ExpiresAt <= nowUnix-leeway ||
		*claims.IssuedAt > nowUnix+leeway || claims.NotBefore != nil && *claims.NotBefore > nowUnix+leeway {
		return nil, errInvalidStaffJWT
	}
	return claims, nil
}

// verificationKey resolves the RSA key for a token. The static PEM key keeps
// precedence and ignores kid; otherwise the key is selected by kid from JWKS.
func (a StaffJWTAuth) verificationKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	if a.Key != nil {
		return a.Key, nil
	}
	if kid == "" || len(kid) > 256 {
		return nil, errInvalidStaffJWT
	}
	verifier := a.jwks
	if verifier == nil {
		// Direct verifyStaffJWT call without Require/NewStaffJWTAuth: fetch
		// through a throwaway cache. Production paths always share one.
		endpoint := a.resolvedJWKSURL()
		if endpoint == "" {
			return nil, errInvalidStaffJWT
		}
		verifier = newStaffJWKS(endpoint)
	}
	return verifier.key(ctx, kid)
}

// staffJWKS caches RSA signing keys fetched from a JWKS endpoint. An unknown
// kid (key rotation) or an expired cache triggers a refresh, throttled so
// attacker-chosen kids cannot force unbounded fetches.
type staffJWKS struct {
	url    string
	client *http.Client

	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	expires   time.Time
	nextFetch time.Time
}

func newStaffJWKS(endpoint string) *staffJWKS {
	return &staffJWKS{
		url: endpoint,
		client: &http.Client{
			Timeout: staffJWKSFetchTimeout,
			// A redirect would silently move trust to another origin.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (v *staffJWKS) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := time.Now()
	if key := v.keys[kid]; key != nil && now.Before(v.expires) {
		return key, nil
	}
	// Bound unknown-kid refreshes and outage retries: a rotated key becomes
	// visible within one refresh interval; callers retry rather than bypass.
	if now.Before(v.nextFetch) {
		return nil, errors.New("JWKS refresh throttled")
	}
	v.nextFetch = now.Add(staffJWKSRefreshInterval)
	keys, err := v.fetch(ctx)
	if err != nil {
		return nil, err
	}
	v.keys = keys
	v.expires = now.Add(staffJWKSCacheTTL)
	if key := keys[kid]; key != nil {
		return key, nil
	}
	return nil, errors.New("unknown JWT key ID")
}

func (v *staffJWKS) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := v.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("JWKS unavailable")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxStaffJWKSBytes+1))
	if err != nil || len(body) > maxStaffJWKSBytes {
		return nil, errors.New("invalid JWKS response")
	}
	var document struct {
		Keys []struct {
			Kty    string   `json:"kty"`
			Kid    string   `json:"kid"`
			Use    string   `json:"use"`
			Alg    string   `json:"alg"`
			N      string   `json:"n"`
			E      string   `json:"e"`
			KeyOps []string `json:"key_ops"`
		} `json:"keys"`
	}
	if json.Unmarshal(body, &document) != nil || len(document.Keys) > maxStaffJWKSKeys {
		return nil, errors.New("invalid JWKS")
	}
	keys := make(map[string]*rsa.PublicKey)
	for _, item := range document.Keys {
		if item.Kty != "RSA" || item.Kid == "" || (item.Use != "" && item.Use != "sig") || (item.Alg != "" && item.Alg != "RS256") {
			continue
		}
		if len(item.KeyOps) > 0 && !staffKeyOpsAllowVerify(item.KeyOps) {
			continue
		}
		modulusBytes, modulusErr := base64.RawURLEncoding.DecodeString(item.N)
		exponentBytes, exponentErr := base64.RawURLEncoding.DecodeString(item.E)
		if modulusErr != nil || exponentErr != nil || len(exponentBytes) == 0 || len(exponentBytes) > 4 {
			return nil, errors.New("invalid RSA JWK")
		}
		modulus := new(big.Int).SetBytes(modulusBytes)
		exponent := new(big.Int).SetBytes(exponentBytes).Int64()
		if modulus.BitLen() < 2048 || modulus.BitLen() > 8192 || exponent < 3 || exponent > 2147483647 || exponent%2 == 0 || keys[item.Kid] != nil {
			return nil, errors.New("unsafe or ambiguous RSA JWK")
		}
		keys[item.Kid] = &rsa.PublicKey{N: modulus, E: int(exponent)}
	}
	if len(keys) == 0 {
		return nil, errors.New("no usable signing keys")
	}
	return keys, nil
}

func staffKeyOpsAllowVerify(keyOps []string) bool {
	for _, op := range keyOps {
		if op == "verify" {
			return true
		}
	}
	return false
}

func audienceContains(raw json.RawMessage, expected string) bool {
	var audience string
	if json.Unmarshal(raw, &audience) == nil {
		return audience == expected
	}
	var audiences []string
	if json.Unmarshal(raw, &audiences) != nil {
		return false
	}
	for _, audience := range audiences {
		if audience == expected {
			return true
		}
	}
	return false
}

func hasGlobalGrant(grants []string, required string) (bool, bool) {
	granted := false
	for _, raw := range grants {
		parts := strings.Split(raw, "#")
		if len(parts) < 2 || len(parts) > 3 || !staffPermissionPattern.MatchString(parts[0]) {
			return false, false
		}
		scope := parts[1]
		switch scope {
		case "GLOBAL":
			if len(parts) != 2 {
				return false, false
			}
		case "WAREHOUSE", "BRANCH", "CHANNEL", "DEPARTMENT", "STORE":
			// Identity also issues BRANCH/CHANNEL grants for other services.
			// Validate their shape without rejecting the whole token; only a
			// GLOBAL grant authorizes Promotion admin operations.
			if len(parts) != 3 || !validScopeID(parts[2]) {
				return false, false
			}
		default:
			return false, false
		}
		if parts[0] == required && scope == "GLOBAL" {
			granted = true
		}
	}
	return granted, true
}

func validScopeID(value string) bool {
	if value == "" || len(value) > 160 || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func staffActorFromRequest(r *http.Request) postgres.CouponActor {
	actor, _ := r.Context().Value(staffActorContextKey{}).(postgres.CouponActor)
	return actor
}
