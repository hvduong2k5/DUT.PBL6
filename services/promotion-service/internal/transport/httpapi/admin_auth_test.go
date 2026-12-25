package httpapi

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// jwksFixture serves a mutable JWKS document so tests can rotate keys.
type jwksFixture struct {
	server  *httptest.Server
	fetches atomic.Int32

	mu   sync.Mutex
	keys map[string]*rsa.PublicKey
}

func newJWKSFixture(t *testing.T, path string, keys map[string]*rsa.PublicKey) *jwksFixture {
	t.Helper()
	fixture := &jwksFixture{keys: keys}
	fixture.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		fixture.fetches.Add(1)
		fixture.mu.Lock()
		current := make(map[string]*rsa.PublicKey, len(fixture.keys))
		for kid, key := range fixture.keys {
			current[kid] = key
		}
		fixture.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwksDocument(t, current))
	}))
	t.Cleanup(fixture.server.Close)
	return fixture
}

func (f *jwksFixture) setKeys(keys map[string]*rsa.PublicKey) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys = keys
}

func jwksDocument(t *testing.T, keys map[string]*rsa.PublicKey) []byte {
	t.Helper()
	type jwk struct {
		Kty string `json:"kty"`
		Kid string `json:"kid"`
		Use string `json:"use"`
		Alg string `json:"alg"`
		N   string `json:"n"`
		E   string `json:"e"`
	}
	document := struct {
		Keys []jwk `json:"keys"`
	}{Keys: []jwk{}}
	for kid, key := range keys {
		document.Keys = append(document.Keys, jwk{
			Kty: "RSA",
			Kid: kid,
			Use: "sig",
			Alg: "RS256",
			N:   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			E:   base64.RawURLEncoding.EncodeToString(new(big.Int).SetInt64(int64(key.E)).Bytes()),
		})
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("marshal JWKS document: %v", err)
	}
	return raw
}

func generateStaffKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate signing key: %v", err)
	}
	return key
}

func signedStaffTokenWithKid(t *testing.T, key *rsa.PrivateKey, kid, issuer string, grants []string) string {
	t.Helper()
	now := time.Now()
	header, err := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": kid})
	if err != nil {
		t.Fatalf("marshal test JWT header: %v", err)
	}
	claims, err := json.Marshal(map[string]any{
		"iss": issuer, "aud": "omama-api", "sub": "identity-subject-1",
		"user_id":           "a0000000-0000-4000-8000-000000000001",
		"principal_type":    "EMPLOYEE",
		"permission_grants": grants,
		"iat":               now.Add(-time.Minute).Unix(),
		"exp":               now.Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("marshal test JWT claims: %v", err)
	}
	message := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign test JWT: %v", err)
	}
	return message + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func serveStaffAuth(auth StaffJWTAuth, token string) int {
	handler := auth.Require(PermissionPromotionView)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response.Code
}

func TestStaffJWTJWKSExplicitURLSelectsKeyByKidAndCaches(t *testing.T) {
	keyA := generateStaffKey(t)
	keyB := generateStaffKey(t)
	fixture := newJWKSFixture(t, "/certs", map[string]*rsa.PublicKey{
		"kid-a": &keyA.PublicKey,
		"kid-b": &keyB.PublicKey,
	})
	auth := NewStaffJWTAuth(nil, testStaffIssuer, "omama-api", fixture.server.URL+"/certs")

	tokenB := signedStaffTokenWithKid(t, keyB, "kid-b", testStaffIssuer, []string{"PROMOTION_VIEW#GLOBAL"})
	if status := serveStaffAuth(auth, tokenB); status != http.StatusNoContent {
		t.Fatalf("kid-b token status=%d want=%d", status, http.StatusNoContent)
	}
	if status := serveStaffAuth(auth, tokenB); status != http.StatusNoContent {
		t.Fatalf("cached kid-b token status=%d want=%d", status, http.StatusNoContent)
	}
	if fetches := fixture.fetches.Load(); fetches != 1 {
		t.Fatalf("JWKS fetches=%d want=1 (second request must use the cache)", fetches)
	}

	// Signed by key A but claiming kid-b: kid selection must not fall back.
	forged := signedStaffTokenWithKid(t, keyA, "kid-b", testStaffIssuer, []string{"PROMOTION_VIEW#GLOBAL"})
	if status := serveStaffAuth(auth, forged); status != http.StatusUnauthorized {
		t.Fatalf("wrong-key-for-kid status=%d want=%d", status, http.StatusUnauthorized)
	}
	// An unknown kid inside the refresh window must not force another fetch.
	unknown := signedStaffTokenWithKid(t, keyA, "kid-unknown", testStaffIssuer, []string{"PROMOTION_VIEW#GLOBAL"})
	if status := serveStaffAuth(auth, unknown); status != http.StatusUnauthorized {
		t.Fatalf("unknown kid status=%d want=%d", status, http.StatusUnauthorized)
	}
	if fetches := fixture.fetches.Load(); fetches != 1 {
		t.Fatalf("JWKS fetches=%d want=1 (unknown kid refresh must be bounded)", fetches)
	}
}

func TestStaffJWTJWKSURLDerivedFromIssuer(t *testing.T) {
	key := generateStaffKey(t)
	fixture := newJWKSFixture(t, "/realms/omama/protocol/openid-connect/certs", map[string]*rsa.PublicKey{
		"kid-a": &key.PublicKey,
	})
	issuer := fixture.server.URL + "/realms/omama"
	auth := NewStaffJWTAuth(nil, issuer, "omama-api", "")
	if auth.jwks == nil || auth.jwks.url != issuer+"/protocol/openid-connect/certs" {
		t.Fatalf("derived JWKS endpoint = %+v", auth.jwks)
	}
	token := signedStaffTokenWithKid(t, key, "kid-a", issuer, []string{"PROMOTION_VIEW#GLOBAL"})
	if status := serveStaffAuth(auth, token); status != http.StatusNoContent {
		t.Fatalf("derived-JWKS token status=%d want=%d", status, http.StatusNoContent)
	}
}

func TestStaffJWTJWKSRefreshOnUnknownKidAfterThrottleWindow(t *testing.T) {
	keyA := generateStaffKey(t)
	keyB := generateStaffKey(t)
	fixture := newJWKSFixture(t, "/certs", map[string]*rsa.PublicKey{"kid-a": &keyA.PublicKey})
	auth := NewStaffJWTAuth(nil, testStaffIssuer, "omama-api", fixture.server.URL+"/certs")

	tokenA := signedStaffTokenWithKid(t, keyA, "kid-a", testStaffIssuer, []string{"PROMOTION_VIEW#GLOBAL"})
	if status := serveStaffAuth(auth, tokenA); status != http.StatusNoContent {
		t.Fatalf("kid-a token status=%d want=%d", status, http.StatusNoContent)
	}

	// Keycloak rotates to kid-b; the first sighting is throttled, then the
	// refresh picks the new key up without a restart.
	fixture.setKeys(map[string]*rsa.PublicKey{"kid-b": &keyB.PublicKey})
	tokenB := signedStaffTokenWithKid(t, keyB, "kid-b", testStaffIssuer, []string{"PROMOTION_VIEW#GLOBAL"})
	if status := serveStaffAuth(auth, tokenB); status != http.StatusUnauthorized {
		t.Fatalf("rotated kid inside throttle window status=%d want=%d", status, http.StatusUnauthorized)
	}
	if fetches := fixture.fetches.Load(); fetches != 1 {
		t.Fatalf("JWKS fetches=%d want=1 before throttle window passes", fetches)
	}
	auth.jwks.mu.Lock()
	auth.jwks.nextFetch = time.Time{}
	auth.jwks.mu.Unlock()
	if status := serveStaffAuth(auth, tokenB); status != http.StatusNoContent {
		t.Fatalf("rotated kid after refresh status=%d want=%d", status, http.StatusNoContent)
	}
	if fetches := fixture.fetches.Load(); fetches != 2 {
		t.Fatalf("JWKS fetches=%d want=2 after unknown-kid refresh", fetches)
	}
}

func TestStaffJWTPEMKeyTakesPrecedenceOverJWKS(t *testing.T) {
	pemKey := generateStaffKey(t)
	jwksKey := generateStaffKey(t)
	fixture := newJWKSFixture(t, "/certs", map[string]*rsa.PublicKey{"kid-b": &jwksKey.PublicKey})
	auth := NewStaffJWTAuth(&pemKey.PublicKey, testStaffIssuer, "omama-api", fixture.server.URL+"/certs")
	if auth.jwks != nil {
		t.Fatal("JWKS cache must not be built when a PEM key is configured")
	}

	pemToken := signedStaffToken(t, pemKey, testStaffIssuer, "omama-api", "EMPLOYEE", []string{"PROMOTION_VIEW#GLOBAL"}, time.Now().Add(time.Hour))
	if status := serveStaffAuth(auth, pemToken); status != http.StatusNoContent {
		t.Fatalf("PEM token status=%d want=%d", status, http.StatusNoContent)
	}
	jwksToken := signedStaffTokenWithKid(t, jwksKey, "kid-b", testStaffIssuer, []string{"PROMOTION_VIEW#GLOBAL"})
	if status := serveStaffAuth(auth, jwksToken); status != http.StatusUnauthorized {
		t.Fatalf("JWKS token with PEM configured status=%d want=%d", status, http.StatusUnauthorized)
	}
	if fetches := fixture.fetches.Load(); fetches != 0 {
		t.Fatalf("JWKS fetches=%d want=0 with PEM precedence", fetches)
	}
}

func TestStaffJWTJWKSUnavailableOrInvalidFailsClosed(t *testing.T) {
	key := generateStaffKey(t)
	fixture := newJWKSFixture(t, "/certs", map[string]*rsa.PublicKey{})
	token := signedStaffTokenWithKid(t, key, "kid-a", testStaffIssuer, []string{"PROMOTION_VIEW#GLOBAL"})

	empty := NewStaffJWTAuth(nil, testStaffIssuer, "omama-api", fixture.server.URL+"/certs")
	if status := serveStaffAuth(empty, token); status != http.StatusUnauthorized {
		t.Fatalf("empty JWKS status=%d want=%d", status, http.StatusUnauthorized)
	}
	invalid := NewStaffJWTAuth(nil, testStaffIssuer, "omama-api", "ftp://keycloak.example/certs")
	if status := serveStaffAuth(invalid, token); status != http.StatusServiceUnavailable {
		t.Fatalf("invalid JWKS URL status=%d want=%d", status, http.StatusServiceUnavailable)
	}
}

func TestStaffJWTBranchAndChannelGrantsDoNotInvalidateToken(t *testing.T) {
	key := generateStaffKey(t)
	auth := StaffJWTAuth{Key: &key.PublicKey, Issuer: testStaffIssuer, Audience: "omama-api"}
	tests := []struct {
		name   string
		grants []string
		want   int
	}{
		{
			name: "branch and channel grants beside global grant",
			grants: []string{
				"PROMOTION_VIEW#BRANCH#BR-1",
				"PROMOTION_VIEW#CHANNEL#web",
				"CATALOG_VIEW#BRANCH#BR-2",
				"PROMOTION_VIEW#GLOBAL",
			},
			want: http.StatusNoContent,
		},
		{
			name:   "only branch and channel scope is valid but not global",
			grants: []string{"PROMOTION_VIEW#BRANCH#BR-1", "PROMOTION_VIEW#CHANNEL#web"},
			want:   http.StatusForbidden,
		},
		{
			name:   "branch grant without scope id is malformed",
			grants: []string{"PROMOTION_VIEW#BRANCH", "PROMOTION_VIEW#GLOBAL"},
			want:   http.StatusUnauthorized,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := signedStaffToken(t, key, testStaffIssuer, "omama-api", "EMPLOYEE", tt.grants, time.Now().Add(time.Hour))
			if status := serveStaffAuth(auth, token); status != tt.want {
				t.Fatalf("status=%d want=%d", status, tt.want)
			}
		})
	}
}

func TestStaffJWTLongSuperAdminTokenAccepted(t *testing.T) {
	key := generateStaffKey(t)
	auth := StaffJWTAuth{Key: &key.PublicKey, Issuer: testStaffIssuer, Audience: "omama-api"}

	// A SUPER_ADMIN token carries the whole permission catalogue; build one
	// well past the old 6144-byte / 128-grant caps but inside the new ones.
	grants := []string{"PROMOTION_VIEW#GLOBAL"}
	for i := 0; i < 299; i++ {
		grants = append(grants, fmt.Sprintf("CATALOG_PERMISSION_%03d#GLOBAL", i))
	}
	token := signedStaffToken(t, key, testStaffIssuer, "omama-api", "EMPLOYEE", grants, time.Now().Add(time.Hour))
	if len(token) <= 6144 || len(token) > maxStaffJWTLength {
		t.Fatalf("test token length=%d, want within (6144, %d]", len(token), maxStaffJWTLength)
	}
	if status := serveStaffAuth(auth, token); status != http.StatusNoContent {
		t.Fatalf("long SUPER_ADMIN token status=%d want=%d", status, http.StatusNoContent)
	}
}

func TestStaffJWTGrantCapStillBounded(t *testing.T) {
	key := generateStaffKey(t)
	auth := StaffJWTAuth{Key: &key.PublicKey, Issuer: testStaffIssuer, Audience: "omama-api"}

	grants := []string{"PROMOTION_VIEW#GLOBAL"}
	for len(grants) <= maxStaffPermissionGrants {
		grants = append(grants, "A#GLOBAL")
	}
	token := signedStaffToken(t, key, testStaffIssuer, "omama-api", "EMPLOYEE", grants, time.Now().Add(time.Hour))
	if len(token) > maxStaffJWTLength {
		t.Fatalf("test token length=%d exceeds cap; grant cap would not be isolated", len(token))
	}
	if status := serveStaffAuth(auth, token); status != http.StatusUnauthorized {
		t.Fatalf("over-cap grants status=%d want=%d", status, http.StatusUnauthorized)
	}
}
