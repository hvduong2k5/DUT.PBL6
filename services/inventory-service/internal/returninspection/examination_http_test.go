package returninspection

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type examinationSpy struct{ calls int }

func (s *examinationSpy) ExaminationReadContext(context.Context, string, string, string, string) (ExaminationContext, error) {
	s.calls++
	return ExaminationContext{}, nil
}
func (s *examinationSpy) RecordExamination(context.Context, string, string, string, string, string, ExaminationCommand) (Examination, bool, error) {
	s.calls++
	return Examination{}, false, nil
}

func TestExaminationSettingsAndDefaultOff(t *testing.T) {
	for _, tc := range []struct{ flag, warehouse, address string }{{"yes", uuid.NewString(), "127.0.0.1:8014"}, {"true", "", "127.0.0.1:8014"}, {"true", uuid.NewString(), "8.8.8.8:8014"}, {"true", uuid.NewString(), ""}, {"true", uuid.NewString(), "127.0.0.1:0"}} {
		_, err := ExaminationSettings(tc.flag, tc.warehouse, tc.address)
		require.Error(t, err)
	}
	for _, flag := range []string{"", "false"} {
		enabled, err := ExaminationSettings(flag, "", "")
		require.NoError(t, err)
		require.False(t, enabled)
	}
	enabled, err := ExaminationSettings("true", uuid.NewString(), "127.0.0.1:8014")
	require.NoError(t, err)
	require.True(t, enabled)
	w := httptest.NewRecorder()
	ExaminationHandler(nil, GoodsOptions{}).ServeHTTP(w, httptest.NewRequest("POST", GoodsPath+uuid.NewString()+"/examination", nil))
	require.Equal(t, 404, w.Code)
	require.Contains(t, w.Body.String(), `"requestId"`)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
}

func TestExaminationDedicatedWarehouseJWTAndStrictIngress(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	warehouse, actor, request := uuid.NewString(), uuid.NewString(), uuid.NewString()
	o := GoodsOptions{true, warehouse, &key.PublicKey, "https://issuer.test/realm", "omama-api"}
	spy := &examinationSpy{}
	claims := func() jwt.MapClaims {
		return jwt.MapClaims{"iss": o.Issuer, "aud": []string{"other", o.Audience}, "sub": "inspector", "user_id": actor, "principal_type": "EMPLOYEE", "iat": time.Now().Add(-time.Minute).Unix(), "exp": time.Now().Add(time.Hour).Unix(), "permission_grants": []string{"RETURN_GOODS_INSPECTION_VIEW#WAREHOUSE#" + warehouse, "RETURN_GOODS_INSPECT#WAREHOUSE#" + warehouse, "ORDER_VIEW#BRANCH#BR-01", "OTHER#CHANNEL#WEB"}}
	}
	sign := func(c jwt.MapClaims) string {
		t.Helper()
		raw, err := jwt.NewWithClaims(jwt.SigningMethodRS256, c).SignedString(key)
		require.NoError(t, err)
		return raw
	}
	path := GoodsPath + request + "/examination"
	command := ExaminationCommand{strings.Repeat("a", 64), uuid.NewString(), []ExaminationLine{{uuid.NewString(), 1, 0, 0}}, "Private reason"}
	raw, err := json.Marshal(command)
	require.NoError(t, err)
	call := func(method, target, token, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "examination-original-key-001")
		if edit != nil {
			edit(r)
		}
		w := httptest.NewRecorder()
		ExaminationHandler(spy, o).ServeHTTP(w, r)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		require.Empty(t, w.Header().Get("Location"))
		if w.Code >= 400 {
			require.Contains(t, w.Body.String(), `"requestId"`)
			require.NotContains(t, w.Body.String(), command.Reason)
		}
		return w
	}
	require.Equal(t, 401, call("GET", path, "", "", nil).Code)
	for _, tc := range []struct {
		edit   func(jwt.MapClaims)
		status int
	}{
		{func(v jwt.MapClaims) { delete(v, "iat") }, 401}, {func(v jwt.MapClaims) { delete(v, "exp") }, 401}, {func(v jwt.MapClaims) { v["iss"] = "https://wrong.test" }, 401}, {func(v jwt.MapClaims) { v["aud"] = "wrong" }, 401}, {func(v jwt.MapClaims) { v["exp"] = time.Now().Add(-time.Hour).Unix() }, 401}, {func(v jwt.MapClaims) { v["iat"] = time.Now().Add(time.Hour).Unix() }, 401}, {func(v jwt.MapClaims) { v["nbf"] = time.Now().Add(time.Hour).Unix() }, 401},
		{func(v jwt.MapClaims) { v["principal_type"] = "CUSTOMER" }, 403}, {func(v jwt.MapClaims) { v["user_id"] = "invalid" }, 403}, {func(v jwt.MapClaims) {
			v["permission_grants"] = []string{"RETURN_GOODS_VIEW#GLOBAL", "RETURN_GOODS_RECEIVE#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL", "INVENTORY_RECEIPT_CREATE#GLOBAL"}
		}, 403}, {func(v jwt.MapClaims) {
			v["permission_grants"] = []string{"RETURN_GOODS_INSPECTION_VIEW#WAREHOUSE#" + uuid.NewString()}
		}, 403}, {func(v jwt.MapClaims) { v["permission_grants"] = []string{"RETURN_GOODS_INSPECTION_VIEW#BRANCH#BR-01"} }, 403}, {func(v jwt.MapClaims) {
			delete(v, "permission_grants")
			v["permissions"] = []string{"RETURN_GOODS_INSPECTION_VIEW", "RETURN_GOODS_INSPECT"}
			v["realm_access"] = map[string]any{"roles": []string{"ADMIN"}}
		}, 403},
	} {
		v := claims()
		tc.edit(v)
		require.Equal(t, tc.status, call("GET", path, sign(v), "", nil).Code)
	}
	view := claims()
	view["permission_grants"] = []string{"RETURN_GOODS_INSPECTION_VIEW#GLOBAL"}
	require.Equal(t, 403, call("POST", path, sign(view), string(raw), nil).Code)
	valid := sign(claims())
	for _, tc := range []struct {
		method, target, body string
		status               int
	}{
		{"GET", path + "?", "", 400}, {"GET", path + "?warehouse_id=spoof", "", 400}, {"GET", path, "{}", 400}, {"GET", path + "/retry", "", 404}, {"GET", strings.Replace(path, "examination", "%65xamination", 1), "", 404}, {"GET", GoodsPath + "../" + request + "/examination", "", 404}, {"PUT", path, string(raw), 405}, {"POST", path, "{}", 400}, {"POST", path, strings.Repeat(" ", 16385), 413}, {"POST", path, strings.Replace(string(raw), `"intact_quantity":1`, `"intact_quantity":1,"intact_quantity":1`, 1), 400}, {"POST", path, strings.Replace(string(raw), `"reason":"Private reason"`, `"reason":"Private reason","actor_id":"forged"`, 1), 400}, {"POST", path, strings.Replace(string(raw), `"reason":"Private reason"`, `"reason":"Private reason","disposition":"RESTOCKABLE"`, 1), 400},
	} {
		require.Equal(t, tc.status, call(tc.method, tc.target, valid, tc.body, nil).Code)
	}
	require.Equal(t, 415, call("POST", path, valid, string(raw), func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }).Code)
	require.Equal(t, 415, call("POST", path, valid, string(raw), func(r *http.Request) { r.Header.Add("Content-Type", "application/json") }).Code)
	require.Equal(t, 400, call("POST", path, valid, string(raw), func(r *http.Request) { r.Header.Add("Idempotency-Key", "replacement-key-0001") }).Code)
	require.Equal(t, 400, call("POST", path, valid, string(raw), func(r *http.Request) { r.Header.Set("Idempotency-Key", "original-key-001,other-key-001") }).Code)
	require.Equal(t, 400, call("POST", path, valid, strings.Replace(string(raw), "Private reason", string([]byte{255}), 1), nil).Code)
	require.Equal(t, 400, call("POST", path, valid, string(raw), func(r *http.Request) { r.Header.Set("Traceparent", "bad") }).Code)
	require.Equal(t, 400, call("POST", path, valid, string(raw), func(r *http.Request) {
		r.Header.Add("Traceparent", "00-11111111111111111111111111111111-2222222222222222-01")
		r.Header.Add("Traceparent", "00-11111111111111111111111111111111-2222222222222222-01")
	}).Code)
	require.Equal(t, 401, call("GET", path, valid, "", func(r *http.Request) { r.Header.Add("Authorization", "Bearer other") }).Code)
	// Exact duplicate and case-aliased signed payloads are rejected before storage.
	claimRaw, err := json.Marshal(claims())
	require.NoError(t, err)
	for _, payload := range []string{strings.Replace(string(claimRaw), `"principal_type":"EMPLOYEE"`, `"principal_type":"CUSTOMER","principal_type":"EMPLOYEE"`, 1), strings.Replace(string(claimRaw), `"principal_type":"EMPLOYEE"`, `"Principal_Type":"EMPLOYEE"`, 1)} {
		input := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + base64.RawURLEncoding.EncodeToString([]byte(payload))
		digest := sha256.Sum256([]byte(input))
		signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		require.NoError(t, err)
		require.Equal(t, 401, call("GET", path, input+"."+base64.RawURLEncoding.EncodeToString(signature), "", nil).Code)
	}
	require.Zero(t, spy.calls)
	require.Equal(t, 200, call("GET", path, valid, "", nil).Code)
	require.Equal(t, 200, call("GET", path, sign(view), "", nil).Code)
	require.Equal(t, 2, spy.calls)
	for _, edit := range []func(){func() { o.Key = nil }, func() { o.WarehouseID = "" }, func() { o.Audience = "" }} {
		old := o
		edit()
		require.Equal(t, 503, call("GET", path, valid, "", nil).Code)
		o = old
	}
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)
	o.Key = &weak.PublicKey
	require.Equal(t, 503, call("GET", path, valid, "", nil).Code)
}

func TestExaminationHTTPRetainedReadLostAckReplayAndNoStockEffects(t *testing.T) {
	db := inspectionDB(t)
	store := Store{db}
	registration, g, c := examinationFixture(t, store)
	actor := uuid.NewString()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	o := GoodsOptions{true, g.WarehouseID, &key.PublicKey, "https://issuer.test/realm", "omama-api"}
	claims := jwt.MapClaims{"iss": o.Issuer, "aud": o.Audience, "sub": "warehouse-inspector", "user_id": actor, "principal_type": "EMPLOYEE", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "permission_grants": []string{"RETURN_GOODS_INSPECTION_VIEW#GLOBAL", "RETURN_GOODS_INSPECT#WAREHOUSE#" + g.WarehouseID}}
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
	require.NoError(t, err)
	h := ExaminationHandler(store, o)
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && posts.Add(1) == 1 {
			retained := httptest.NewRecorder()
			h.ServeHTTP(retained, r)
			require.Equal(t, 201, retained.Code)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(503)
			_, _ = w.Write([]byte(`{"code":"DEPENDENCY_UNAVAILABLE"}`))
			return
		}
		h.ServeHTTP(w, r)
	}))
	defer server.Close()
	raw, err := json.Marshal(c)
	require.NoError(t, err)
	path := GoodsPath + registration.ID + "/examination"
	call := func(method, target, key, body string) (int, []byte) {
		t.Helper()
		r, err := http.NewRequest(method, server.URL+target, strings.NewReader(body))
		require.NoError(t, err)
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-User-Id", "forged")
		r.Header.Set("Traceparent", "00-11111111111111111111111111111111-2222222222222222-01")
		response, err := server.Client().Do(r)
		require.NoError(t, err)
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		require.Equal(t, "no-store", response.Header.Get("Cache-Control"))
		require.NotContains(t, string(data), c.Reason)
		require.NotContains(t, string(data), key)
		return response.StatusCode, data
	}
	status, rawContext := call("GET", path, "unused-get-key-001", "")
	require.Equal(t, 200, status)
	var before struct {
		Data ExaminationContext `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rawContext, &before))
	require.Nil(t, before.Data.Examination)
	require.Equal(t, g, before.Data.Goods)
	require.Equal(t, registration, before.Data.Registration)
	t.Logf("EXAMINATION_HTTP_CONTEXT=%s", rawContext)
	status, _ = call("POST", path, "http-examination-original-key", string(raw))
	require.Equal(t, 503, status)
	status, read := call("GET", path, "unused-get-key-001", "")
	require.Equal(t, 200, status)
	var after struct {
		Data ExaminationContext `json:"data"`
	}
	require.NoError(t, json.Unmarshal(read, &after))
	require.NotNil(t, after.Data.Examination)
	require.Equal(t, actor, after.Data.Examination.ActorID)
	require.Equal(t, "QUARANTINE", after.Data.Examination.Disposition)
	require.Equal(t, g, after.Data.Goods)
	status, result := call("POST", path, "http-examination-original-key", string(raw))
	require.Equal(t, 200, status)
	var replay struct {
		Data Examination `json:"data"`
	}
	require.NoError(t, json.Unmarshal(result, &replay))
	require.Equal(t, *after.Data.Examination, replay.Data)
	t.Logf("EXAMINATION_HTTP_CONTEXT=%s", read)
	t.Logf("EXAMINATION_HTTP_RESULT=%s", result)
	status, _ = call("POST", path, "http-examination-replacement-key", string(raw))
	require.Equal(t, 409, status)
	changed := c
	changed.Reason = "Changed private reason"
	changedRaw, err := json.Marshal(changed)
	require.NoError(t, err)
	status, _ = call("POST", path, "http-examination-original-key", string(changedRaw))
	require.Equal(t, 409, status)
	changed = c
	changed.Lines = append([]ExaminationLine(nil), c.Lines...)
	changed.Lines[0].Undetermined++
	changedRaw, err = json.Marshal(changed)
	require.NoError(t, err)
	status, _ = call("POST", path, "http-examination-original-key", string(changedRaw))
	require.Equal(t, 409, status)
	originalToken := token
	claims["user_id"] = uuid.NewString()
	token, err = jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
	require.NoError(t, err)
	status, _ = call("POST", path, "http-examination-original-key", string(raw))
	require.Equal(t, 409, status)
	token = originalToken
	status, errorBody := call("GET", GoodsPath+uuid.NewString()+"/examination", "unused-get-key-001", "")
	require.Equal(t, 404, status)
	t.Logf("EXAMINATION_HTTP_ERROR=%s", errorBody)
	fresh, _ := goodsFixture(t, store)
	status, _ = call("GET", GoodsPath+fresh.ID+"/examination", "unused-get-key-001", "")
	require.Equal(t, 409, status)
	var eventRaw []byte
	require.NoError(t, db.QueryRow("SELECT payload FROM inventory_return_inspection_outbox").Scan(&eventRaw))
	var event ExaminationEvent
	require.NoError(t, json.Unmarshal(eventRaw, &event))
	require.Equal(t, "00-11111111111111111111111111111111-2222222222222222-01", event.Traceparent)
	for _, table := range []string{"inventory_items", "batches", "stock_receipts", "stock_adjustments", "stock_reservations", "outbox_events"} {
		var count int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&count))
		if table == "outbox_events" {
			require.Zero(t, nonAuditOutbox(t, db), table)
			continue
		}
		require.Zero(t, count, table)
	}
	var count int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM inventory_return_inspection_outbox").Scan(&count))
	require.Equal(t, 1, count)
	foreignOptions := o
	foreignOptions.WarehouseID = uuid.NewString()
	foreignRequest := httptest.NewRequest("GET", path, nil)
	foreignRequest.Header.Set("Authorization", "Bearer "+token)
	foreignResponse := httptest.NewRecorder()
	ExaminationHandler(store, foreignOptions).ServeHTTP(foreignResponse, foreignRequest)
	require.Equal(t, 403, foreignResponse.Code)
	require.NoError(t, db.Close())
	status, _ = call("GET", path, "unused-get-key-001", "")
	require.Equal(t, 503, status)
}
