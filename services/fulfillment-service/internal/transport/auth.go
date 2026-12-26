package transport

import (
	"context"
	"crypto/rsa"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/golang-jwt/jwt/v5"
	d "github.com/omamx/fulfillment-service/internal/domain"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

const jwtClockSkew = 30 * time.Second

type Claims struct {
	UserID           string   `json:"user_id"`
	Service          string   `json:"service"`
	PermissionGrants []string `json:"permission_grants"`
	jwt.RegisteredClaims
}
type Auth struct {
	Key            *rsa.PublicKey
	Issuer         string
	StaffAudience  string
	InternalTokens map[string]string
	// JWKSURL overrides the endpoint derived from Issuer
	// (<issuer>/protocol/openid-connect/certs). When Key is nil the signing
	// key is resolved from JWKS by kid, like Care/Promotion, so a deploy
	// only needs FULFILLMENT_JWT_ISSUER instead of a pinned PEM file that
	// silently rejects every staff token when missing or rotated.
	JWKSURL string
	jwks    *jwksCache
}

type jwksCache struct {
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	expires   time.Time
	nextFetch time.Time
}

// WithJWKS returns a copy sharing one JWKS cache across requests.
func (a Auth) WithJWKS() Auth {
	if a.jwks == nil {
		a.jwks = &jwksCache{}
	}
	return a
}

func (a Auth) jwksURL() string {
	if explicit := strings.TrimSpace(a.JWKSURL); explicit != "" {
		return explicit
	}
	issuer := strings.TrimRight(strings.TrimSpace(a.Issuer), "/")
	if issuer == "" {
		return ""
	}
	return issuer + "/protocol/openid-connect/certs"
}

func (a Auth) signingKey(token *jwt.Token) (any, error) {
	if a.Key != nil {
		return a.Key, nil
	}
	kid, _ := token.Header["kid"].(string)
	endpoint := a.jwksURL()
	if kid == "" || endpoint == "" {
		return nil, errors.New("no signing key configured")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil ||
		(parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, errors.New("invalid JWKS URL")
	}
	cache := a.jwks
	if cache == nil {
		cache = &jwksCache{}
	}
	return cache.key(endpoint, kid)
}

func (c *jwksCache) key(endpoint, kid string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if key := c.keys[kid]; key != nil && now.Before(c.expires) {
		return key, nil
	}
	if now.Before(c.nextFetch) {
		return nil, errors.New("JWKS refresh throttled")
	}
	c.nextFetch = now.Add(15 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("JWKS unavailable")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(body) > 1<<20 {
		return nil, errors.New("invalid JWKS response")
	}
	var document struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if json.Unmarshal(body, &document) != nil || len(document.Keys) > 100 {
		return nil, errors.New("invalid JWKS")
	}
	keys := map[string]*rsa.PublicKey{}
	for _, item := range document.Keys {
		if item.Kty != "RSA" || item.Kid == "" || (item.Use != "" && item.Use != "sig") || (item.Alg != "" && item.Alg != "RS256") {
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
	c.keys = keys
	c.expires = now.Add(5 * time.Minute)
	if key := keys[kid]; key != nil {
		return key, nil
	}
	return nil, errors.New("unknown JWT key ID")
}

func (a Auth) Verify(header, audience string) (d.Principal, error) {
	if len(header) > 32768 {
		return d.Principal{}, d.Fail("UNAUTHENTICATED", 401)
	}
	if audience == "fulfillment-internal" && len(a.InternalTokens) > 0 {
		for service, token := range a.InternalTokens {
			if len(token) >= 32 && subtle.ConstantTimeCompare([]byte(header), []byte("Bearer "+token)) == 1 {
				return d.Principal{Service: service}, nil
			}
		}
		return d.Principal{}, d.Fail("UNAUTHENTICATED", 401)
	}
	issuer := strings.TrimRight(strings.TrimSpace(a.Issuer), "/")
	if (a.Key == nil && a.jwksURL() == "") || issuer == "" || !strings.HasPrefix(header, "Bearer ") {
		return d.Principal{}, d.Fail("UNAUTHENTICATED", 401)
	}
	c := &Claims{}
	token, e := jwt.ParseWithClaims(strings.TrimPrefix(header, "Bearer "), c, a.signingKey, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(issuer), jwt.WithAudience(audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithLeeway(jwtClockSkew))
	if e != nil || !token.Valid || c.Subject == "" {
		return d.Principal{}, d.Fail("UNAUTHENTICATED", 401)
	}
	if audience != "fulfillment-internal" {
		if c.Service != "" || !d.UUID(c.UserID) {
			return d.Principal{}, d.Fail("EMPLOYEE_REQUIRED", 403)
		}
		return a.staff(c)
	}
	if c.Service != "fulfillment-service" && c.Service != "order-service" && c.Service != "inventory-service" && c.Service != "shipping-service" {
		return d.Principal{}, d.Fail("FORBIDDEN", 403)
	}
	return d.Principal{ID: c.UserID, Service: c.Service}, nil
}

var staffPermissionCode = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.:-]{0,159}$`)

func authorizationValue(value string) bool {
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

// Staff authorization comes from the token's permission_grants claim —
// "PERM#SCOPE_TYPE" for GLOBAL grants, "PERM#SCOPE_TYPE#SCOPE_ID" otherwise —
// projected onto the token by Identity's permission sync, the same contract
// Profile and Order consume. A token that carries the claim (even as an
// empty list) is a staff token and is authorized from this signed snapshot
// alone; a token without it is not staff and is rejected here. There is no
// per-request /users/me lookup anymore. Only FULFILLMENT_* grants take
// effect, and their scopes collapse into the principal's Global/Warehouses
// sets exactly as the previous ADMIN role/scope mapping did.
func (a Auth) staff(c *Claims) (d.Principal, error) {
	if c.PermissionGrants == nil {
		return d.Principal{}, d.Fail("EMPLOYEE_REQUIRED", 403)
	}
	if len(c.PermissionGrants) > 1024 {
		return d.Principal{}, d.Fail("UNAUTHENTICATED", 401)
	}
	actor := d.Principal{ID: c.UserID}
	seenPermissions := map[string]bool{}
	seenWarehouses := map[string]bool{}
	for _, raw := range c.PermissionGrants {
		// SUPER_ADMIN tokens carry the whole 152-code catalogue, including
		// grants scoped STORE/REGION/BRANCH/CHANNEL/BUSINESS_UNIT for other
		// services. Skip anything that is not a well-formed FULFILLMENT_*
		// grant instead of rejecting the whole token as UNAUTHENTICATED
		// (same fix Care/Profile already carry); skipping never elevates.
		parts := strings.Split(raw, "#")
		if len(parts) < 2 || len(parts) > 3 || !staffPermissionCode.MatchString(parts[0]) {
			continue
		}
		code, scopeType := parts[0], parts[1]
		if !strings.HasPrefix(code, "FULFILLMENT_") {
			continue
		}
		var scopeID string
		switch scopeType {
		case "GLOBAL":
			if len(parts) != 2 {
				continue
			}
		case "WAREHOUSE", "DEPARTMENT":
			if len(parts) != 3 || !authorizationValue(parts[2]) {
				continue
			}
			scopeID = parts[2]
		default:
			continue
		}
		if !seenPermissions[code] {
			seenPermissions[code] = true
			actor.Permissions = append(actor.Permissions, code)
		}
		switch scopeType {
		case "GLOBAL":
			actor.Global = true
		case "WAREHOUSE":
			if !seenWarehouses[scopeID] {
				seenWarehouses[scopeID] = true
				actor.Warehouses = append(actor.Warehouses, scopeID)
			}
		}
	}
	if len(actor.Permissions) == 0 {
		return d.Principal{}, d.Fail("FULFILLMENT_ADMIN_REQUIRED", 403)
	}
	return actor, nil
}

type principalKey struct{}

func principal(ctx context.Context) d.Principal {
	v, _ := ctx.Value(principalKey{}).(d.Principal)
	return v
}
func (a Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		audience := a.StaffAudience
		if audience == "" {
			audience = "omama-api"
		}
		p, e := a.Verify(r.Header.Get("Authorization"), audience)
		if e != nil {
			writeError(w, r, e)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	})
}
