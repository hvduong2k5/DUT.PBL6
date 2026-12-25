package httpapi

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestJWTStaffAuthenticatorValidatesIdentityTokenAndMapsCareGrants(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	const keyID = "care-test-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(testJWKS(keyID, &privateKey.PublicKey)))
	}))
	defer server.Close()

	authenticator, err := NewJWTStaffAuthenticator(server.URL+"/realms/omama", "omama-api", server.URL+"/jwks")
	require.NoError(t, err)
	actorID := uuid.New()
	token := signedCareTestToken(t, privateKey, keyID, map[string]any{
		"iss": server.URL + "/realms/omama", "sub": uuid.NewString(), "aud": []string{"order-api", "omama-api"},
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Add(-time.Second).Unix(), "typ": "Bearer",
		"user_id": actorID.String(), "principal_type": "EMPLOYEE",
		"permission_grants": []string{"traceability.read_internal#GLOBAL", "TICKET_QUEUE_VIEW#GLOBAL", "TICKET_REPLY#GLOBAL", "TICKET_CONVERSATION_VIEW#GLOBAL", "TICKET_INTERNAL_NOTE_VIEW#GLOBAL", "TICKET_CONTEXT_VIEW#GLOBAL", "RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_DECIDE#GLOBAL", "RETURN_EVIDENCE_VIEW#GLOBAL", "ORDER_VIEW#GLOBAL"},
	})

	actor, err := authenticator.Authenticate(context.Background(), "Bearer "+token)
	require.NoError(t, err)
	require.Equal(t, actorID, actor.ID)
	require.Equal(t, "EMPLOYEE", actor.PrincipalType)
	require.Contains(t, actor.Permissions, "TICKET_QUEUE_VIEW")
	require.Contains(t, actor.Permissions, "TICKET_REPLY")
	require.Contains(t, actor.Permissions, "TICKET_CONVERSATION_VIEW")
	require.Contains(t, actor.Permissions, "TICKET_INTERNAL_NOTE_VIEW")
	require.Contains(t, actor.Permissions, "TICKET_CONTEXT_VIEW")
	require.Contains(t, actor.Permissions, "RETURN_CASE_VIEW")
	require.Contains(t, actor.Permissions, "RETURN_CASE_DECIDE")
	require.Contains(t, actor.Permissions, "RETURN_EVIDENCE_VIEW")
	require.NotContains(t, actor.Permissions, "ORDER_VIEW")
}

func TestJWTStaffAuthenticatorDoesNotAuthorizeNonGlobalOrCustomerGrants(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	const keyID = "care-test-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(testJWKS(keyID, &privateKey.PublicKey)))
	}))
	defer server.Close()
	authenticator, err := NewJWTStaffAuthenticator(server.URL+"/realms/omama", "omama-api", server.URL+"/jwks")
	require.NoError(t, err)

	claims := map[string]any{
		"iss": server.URL + "/realms/omama", "sub": uuid.NewString(), "aud": "omama-api",
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Add(-time.Second).Unix(), "typ": "Bearer",
		"user_id": uuid.NewString(), "principal_type": "EMPLOYEE",
		"permission_grants": []string{"TICKET_QUEUE_VIEW#WAREHOUSE#WH-HCM-01"},
	}
	token := signedCareTestToken(t, privateKey, keyID, claims)
	actor, err := authenticator.Authenticate(context.Background(), "Bearer "+token)
	require.NoError(t, err)
	require.Empty(t, actor.Permissions)

	warehouse := uuid.New()
	for grant, want := range map[string]uuid.UUID{
		"RETURN_REPLACEMENT_ISSUE#GLOBAL":                          uuid.Nil,
		"RETURN_GOODS_RECEIVE#WAREHOUSE#" + warehouse.String():     uuid.Nil,
		"RETURN_REPLACEMENT_ISSUE#WAREHOUSE#" + warehouse.String(): warehouse,
	} {
		claims["permission_grants"] = []string{grant}
		token = signedCareTestToken(t, privateKey, keyID, claims)
		scoped, e := authenticator.Authenticate(context.Background(), "Bearer "+token)
		require.NoError(t, e)
		require.Equal(t, want, scoped.ReplacementWarehouse)
		require.Empty(t, scoped.Permissions)
	}
	globalAuth, err := NewJWTStaffAuthenticator(server.URL+"/realms/omama", "omama-api", server.URL+"/jwks", warehouse.String())
	require.NoError(t, err)
	claims["permission_grants"] = []string{"RETURN_REPLACEMENT_ISSUE#GLOBAL"}
	token = signedCareTestToken(t, privateKey, keyID, claims)
	globalScoped, err := globalAuth.Authenticate(context.Background(), "Bearer "+token)
	require.NoError(t, err)
	require.Equal(t, warehouse, globalScoped.ReplacementWarehouse)
	claims["principal_type"] = "CUSTOMER"
	claims["permission_grants"] = []string{"TICKET_QUEUE_VIEW#GLOBAL"}
	token = signedCareTestToken(t, privateKey, keyID, claims)
	_, err = authenticator.Authenticate(context.Background(), "Bearer "+token)
	require.ErrorIs(t, err, errStaffUnauthenticated)
}

func TestJWTStaffAuthenticatorRejectsWrongAudience(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	const keyID = "care-test-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(testJWKS(keyID, &privateKey.PublicKey)))
	}))
	defer server.Close()
	authenticator, err := NewJWTStaffAuthenticator(server.URL+"/realms/omama", "omama-api", server.URL+"/jwks")
	require.NoError(t, err)
	token := signedCareTestToken(t, privateKey, keyID, map[string]any{
		"iss": server.URL + "/realms/omama", "sub": uuid.NewString(), "aud": "order-api",
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Add(-time.Second).Unix(), "typ": "Bearer",
		"user_id": uuid.NewString(), "principal_type": "EMPLOYEE", "permission_grants": []string{"TICKET_QUEUE_VIEW#GLOBAL"},
	})
	_, err = authenticator.Authenticate(context.Background(), "Bearer "+token)
	require.ErrorIs(t, err, errStaffUnauthenticated)
}

func TestJWTStaffAuthenticatorAcceptsSuperAdminSizedToken(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	const keyID = "care-test-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(testJWKS(keyID, &privateKey.PublicKey)))
	}))
	defer server.Close()
	authenticator, err := NewJWTStaffAuthenticator(server.URL+"/realms/omama", "omama-api", server.URL+"/jwks")
	require.NoError(t, err)
	grants := []string{"TICKET_QUEUE_VIEW#GLOBAL", "RETURN_CASE_VIEW#GLOBAL"}
	for i := 0; i < 200; i++ {
		grants = append(grants, "SOME_LONG_PERMISSION_NAME_"+strconv.Itoa(i)+"_MANAGE#GLOBAL")
	}
	token := signedCareTestToken(t, privateKey, keyID, map[string]any{
		"iss": server.URL + "/realms/omama", "sub": uuid.NewString(), "aud": "omama-api",
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Add(-time.Second).Unix(), "typ": "Bearer",
		"user_id": uuid.NewString(), "principal_type": "EMPLOYEE", "permission_grants": grants,
	})
	require.Greater(t, len("Bearer "+token), 8192)
	actor, err := authenticator.Authenticate(context.Background(), "Bearer "+token)
	require.NoError(t, err)
	require.Contains(t, actor.Permissions, "TICKET_QUEUE_VIEW")
	require.Contains(t, actor.Permissions, "RETURN_CASE_VIEW")
}

func signedCareTestToken(t *testing.T, key *rsa.PrivateKey, keyID string, claims map[string]any) string {
	t.Helper()
	header, err := json.Marshal(map[string]string{"alg": "RS256", "kid": keyID, "typ": "JWT"})
	require.NoError(t, err)
	body, err := json.Marshal(claims)
	require.NoError(t, err)
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(body)
	digest := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	require.NoError(t, err)
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func testJWKS(keyID string, key *rsa.PublicKey) string {
	modulus := base64.RawURLEncoding.EncodeToString(key.N.Bytes())
	exponent := big.NewInt(int64(key.E)).Bytes()
	return `{"keys":[{"kty":"RSA","kid":"` + keyID + `","use":"sig","alg":"RS256","n":"` + modulus + `","e":"` + base64.RawURLEncoding.EncodeToString(exponent) + `"}]}`
}

func TestCanonicalCarePermissionAliases(t *testing.T) {
	for input, expected := range map[string]string{
		" care.tickets.read ":      "TICKET_QUEUE_VIEW",
		"care.tickets.claim":       "TICKET_CLAIM",
		"care.return.cases.decide": "RETURN_CASE_DECIDE",
		"ticket_reply":             "TICKET_REPLY",
	} {
		require.Equal(t, expected, canonicalCarePermission(input))
	}
	require.Equal(t, "TICKET_QUEUE_VIEW", canonicalCarePermission("ticket_queue_view"))
}

func TestCareGrantsAcceptIdentityScopesWithoutElevatingPermissions(t *testing.T) {
	permissions := map[string]struct{}{}
	require.NoError(t, validateCarePermissionGrants([]string{
		"RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL",
		"traceability.approve#GLOBAL", "traceability.edit#WAREHOUSE#WH-01",
		"ORDER_VIEW#BRANCH#BR-01", "CATALOG_VIEW#CHANNEL#WEB",
		"RETURN_CASE_DECIDE#BRANCH#BR-01", "RETURN_CASE_REFUND_WITHOUT_RETURN#CHANNEL#WEB",
		"TICKET_QUEUE_VIEW#WAREHOUSE#WH-01", "TICKET_REPLY#DEPARTMENT#LEGACY",
		"ORDER_VIEW#STORE#ST-01", "CATALOG_VIEW#REGION#HN", "PAYMENT_VIEW#BUSINESS_UNIT#BU-01",
		"RETURN_CASE_DECIDE#STORE#ST-01",
	}, permissions))
	require.Equal(t, map[string]struct{}{"RETURN_CASE_VIEW": {}, "RETURN_CASE_REVIEW": {}}, permissions)
	for _, grant := range []string{"traceability.#GLOBAL", "traceability.edit#GLOBAL#WH-01", "ticket_reply#GLOBAL", "ORDER_VIEW#BRANCH", "ORDER_VIEW#CHANNEL#", "ORDER_VIEW#CHANNEL#WEB#EXTRA", "ORDER_VIEW#GLOBAL#BR-01", "ORDER_VIEW#UNKNOWN#X", "ORDER_VIEW#BRANCH#bad\nvalue"} {
		require.ErrorIs(t, validateCarePermissionGrants([]string{grant}, map[string]struct{}{}), errStaffUnauthenticated)
	}
}
