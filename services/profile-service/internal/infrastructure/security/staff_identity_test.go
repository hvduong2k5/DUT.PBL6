package security

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/omamx/profile-service/internal/config"
	"github.com/omamx/profile-service/internal/domain"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestStaffUsesSignedJWTGrantsWithoutIdentityLookup(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	id, subject := uuid.NewString(), uuid.NewString()
	var identityCalls atomic.Int32
	var legacyEmployee atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/certs" {
			json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{"kty": "RSA", "kid": "key", "alg": "RS256", "use": "sig", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
			return
		}
		identityCalls.Add(1)
		if legacyEmployee.Load() {
			json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"principalId": id, "idpSubject": subject, "principalType": "EMPLOYEE", "provisioningStatus": "ACTIVE", "permissionGrants": []any{map[string]any{"permissionCode": "EMPLOYEE_PROFILE_VIEW", "scopeType": "GLOBAL"}}}})
			return
		}
		w.WriteHeader(503)
	}))
	defer server.Close()
	verifier, err := NewOIDCIdentity(&config.Config{AuthMode: "keycloak", OIDCIssuer: server.URL, OIDCAudience: "omama-api", OIDCJWKSURL: server.URL + "/certs", IdentityURL: server.URL, OIDCAllowLocalHTTP: true})
	if err != nil {
		t.Fatal(err)
	}
	sign := func(edit func(jwt.MapClaims)) string {
		claims := jwt.MapClaims{"iss": server.URL, "aud": "omama-api", "sub": subject, "user_id": id, "typ": "Bearer", "iat": time.Now().Add(-time.Minute).Unix(), "exp": time.Now().Add(time.Hour).Unix(),
			"permission_grants": []string{"EMPLOYEE_PROFILE_VIEW#GLOBAL", "EMPLOYEE_PROFILE_SENSITIVE_VIEW#DEPARTMENT#B"},
			"realm_access":      map[string]any{"roles": []string{"ADMIN", "CUSTOMER"}}, "permissions": []string{"EMPLOYEE_PROFILE_SENSITIVE_VIEW"}}
		if edit != nil {
			edit(claims)
		}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		token.Header["kid"] = "key"
		raw, e := token.SignedString(key)
		if e != nil {
			t.Fatal(e)
		}
		return "Bearer " + raw
	}
	original := sign(nil)
	p, err := verifier.Authenticate(context.Background(), original)
	if err != nil || p.Role != "EMPLOYEE" || len(p.Grants) != 2 {
		t.Fatalf("staff token: %+v %v", p, err)
	}
	if identityCalls.Load() != 0 {
		t.Fatal("staff auth called Identity")
	}

	// New tokens reflect revocation. Previously issued tokens retain their signed
	// snapshot until expiry instead of reading the current /users/me permissions.
	empty := sign(func(c jwt.MapClaims) { c["permission_grants"] = []string{} })
	p, err = verifier.Authenticate(context.Background(), empty)
	if err != nil || len(p.Grants) != 0 {
		t.Fatal("role or flat permissions bypassed empty grants", p, err)
	}
	p, err = verifier.Authenticate(context.Background(), original)
	if err != nil || len(p.Grants) != 2 {
		t.Fatal("existing JWT snapshot changed", p, err)
	}
	for name, edit := range map[string]func(jwt.MapClaims){
		"service credential": func(c jwt.MapClaims) { c["service"] = "order-service" },
		"grants as objects": func(c jwt.MapClaims) {
			c["permission_grants"] = []any{map[string]any{"permissionCode": "EMPLOYEE_PROFILE_VIEW", "scopeType": "GLOBAL"}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := verifier.Authenticate(context.Background(), sign(edit)); err == nil {
				t.Fatal("unsafe claims accepted")
			}
		})
	}
	if identityCalls.Load() != 0 {
		t.Fatal("malformed staff token fell back to Identity")
	}
	// Identity V20 defines dotted codes. Keep well-formed signed grants from
	// other services, but never interpret them as Profile permissions.
	foreign := sign(func(c jwt.MapClaims) {
		c["permission_grants"] = []string{
			"CUSTOMER_PROFILE_VIEW#GLOBAL", "ORDER_VIEW#STORE#S1", "ORDER_VIEW#REGION#R1",
			"ORDER_VIEW#BUSINESS_UNIT#B1", "traceability.edit#GLOBAL",
			"BAD#UNKNOWN#A", "NO_SCOPE", "#GLOBAL", "EMPLOYEE_PROFILE_VIEW#GLOBAL#A",
			"EMPLOYEE_PROFILE_VIEW#DEPARTMENT", "EMPLOYEE_PROFILE_VIEW#UNKNOWN#A",
		}
	})
	p, err = verifier.Authenticate(context.Background(), foreign)
	want := []domain.PermissionGrant{
		{PermissionCode: "CUSTOMER_PROFILE_VIEW", ScopeType: "GLOBAL"},
		{PermissionCode: "ORDER_VIEW", ScopeType: "STORE", ScopeID: "S1"},
		{PermissionCode: "ORDER_VIEW", ScopeType: "REGION", ScopeID: "R1"},
		{PermissionCode: "ORDER_VIEW", ScopeType: "BUSINESS_UNIT", ScopeID: "B1"},
		{PermissionCode: "traceability.edit", ScopeType: "GLOBAL"},
	}
	if err != nil || p.Role != "EMPLOYEE" || len(p.Grants) != len(want) || identityCalls.Load() != 0 {
		t.Fatalf("unexpected signed staff grants: %v %v", p.Grants, err)
	}
	for _, grant := range want {
		if !slices.Contains(p.Grants, grant) {
			t.Errorf("missing signed grant %+v", grant)
		}
	}
	if domain.ScopeFor(p.Grants, "EMPLOYEE_PROFILE_VIEW", "DEPARTMENT").Allows("A") {
		t.Fatal("unrelated or malformed grants enabled employee profile access")
	}
	// SUPER_ADMIN carries the whole permission catalogue (139 grants after
	// V52), so its token exceeds the old 8192-byte / 128-grant caps and may
	// include BRANCH/CHANNEL scoped grants identity can issue.
	superAdmin := sign(func(c jwt.MapClaims) {
		grants := []string{"CUSTOMER_PROFILE_VIEW#GLOBAL", "ORDER_VIEW#BRANCH#HUE", "PROMOTION_VIEW#CHANNEL#WEB"}
		for i := len(grants); i < 139; i++ {
			grants = append(grants, fmt.Sprintf("CATALOGUE_PERMISSION_%03d_WITH_A_LONGER_CODE#GLOBAL", i))
		}
		c["permission_grants"] = grants
	})
	if len(superAdmin) <= 8192 {
		t.Fatalf("super admin fixture token too small: %d bytes", len(superAdmin))
	}
	p, err = verifier.Authenticate(context.Background(), superAdmin)
	if err != nil || p.Role != "EMPLOYEE" || len(p.Grants) != 139 {
		t.Fatalf("super admin token: %+v %v", p, err)
	}
	legacyEmployee.Store(true)
	legacy := sign(func(c jwt.MapClaims) {
		delete(c, "permission_grants")
	})
	if _, err := verifier.Authenticate(context.Background(), legacy); err == nil {
		t.Fatal("legacy employee obtained staff access through /users/me")
	}
}
