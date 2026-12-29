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
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"dut-pbl6/inventory-service/migrations"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func goodsFixture(t *testing.T, s Store) (Receipt, GoodsCommand) {
	t.Helper()
	r := scopeFixture()
	r.Lines = append(r.Lines, Line{uuid.NewString(), "line-2", "other-retail-label", 3})
	registration, _, e := s.Register(context.Background(), r, uuid.NewString())
	require.NoError(t, e)
	return registration, GoodsCommand{registration.ScopeHash, []GoodsLine{{r.Lines[0].CaseLineID, 1}, {r.Lines[1].CaseLineID, 0}}, "Physical count verified"}
}
func TestGoodsCanonicalCommandAndConfiguration(t *testing.T) {
	c := GoodsCommand{strings.Repeat("a", 64), []GoodsLine{{uuid.NewString(), 1}}, "Verified"}
	raw, e := c.canonical()
	require.NoError(t, e)
	_, e = decodeGoods(raw)
	require.NoError(t, e)
	for _, bad := range []string{`{}`, `null`, string(raw) + `{}`, strings.Replace(string(raw), `"received_quantity":1`, `"received_quantity":1,"received_quantity":1`, 1), strings.Replace(string(raw), `"received_quantity":1`, `"received_quantity":null`, 1), strings.Replace(string(raw), `"received_quantity":1`, `"Received_quantity":1`, 1), strings.Replace(string(raw), `"received_quantity":1`, `"received_quantity":2147483648`, 1), strings.Replace(string(raw), `"received_quantity":1`, `"received_quantity":0`, 1), strings.Replace(string(raw), `"received_quantity":1`, `"received_quantity":-1`, 1), strings.Replace(string(raw), `"reason":"Verified"`, `"reason":"Verified","warehouse_id":"forged"`, 1), strings.Replace(string(raw), `"reason":"Verified"`, `"reason":null`, 1), strings.Repeat(" ", 16385)} {
		_, e = decodeGoods([]byte(bad))
		require.Error(t, e, bad)
	}
	c.Lines = append(c.Lines, c.Lines[0])
	_, e = c.canonical()
	require.Error(t, e)
	warehouse := uuid.NewString()
	for _, input := range []struct{ flag, id, addr string }{{"yes", warehouse, "127.0.0.1:8014"}, {"true", "", "127.0.0.1:8014"}, {"true", warehouse, ""}, {"true", warehouse, "8.8.8.8:8014"}, {"true", warehouse, "127.0.0.1:0"}} {
		_, e = GoodsSettings(input.flag, input.id, input.addr)
		require.Error(t, e)
	}
	enabled, e := GoodsSettings("false", "", "")
	require.NoError(t, e)
	require.False(t, enabled)
	enabled, e = GoodsSettings("true", warehouse, "127.0.0.1:8014")
	require.NoError(t, e)
	require.True(t, enabled)
}
func TestGoodsJournalConcurrencyBindingAndNoStockMutation(t *testing.T) {
	db := inspectionDB(t)
	s := Store{db}
	ctx := context.Background()
	registration, c := goodsFixture(t, s)
	warehouse, actor, key := uuid.NewString(), uuid.NewString(), uuid.NewString()
	_, e := db.Exec(`INSERT INTO inventory_items(sku,physical_qty,reserved_qty) VALUES('goods-stock-probe',17,3)`)
	require.NoError(t, e)
	baseline := map[string]int{}
	for _, table := range []string{"batches", "stock_receipts", "stock_adjustments", "stock_reservations", "outbox_events"} {
		var count int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&count))
		if table == "outbox_events" {
			count = nonAuditOutbox(t, db)
		}
		baseline[table] = count
	}
	originalLines := append([]GoodsLine(nil), c.Lines...)
	initial, e := s.GoodsRead(ctx, registration.ID, warehouse, actor, uuid.NewString())
	require.NoError(t, e)
	require.Nil(t, initial.Receipt)
	require.Len(t, initial.Lines, 2)
	type result struct {
		r       GoodsReceipt
		created bool
		e       error
	}
	ch := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() {
			r, created, e := s.GoodsReceive(ctx, registration.ID, warehouse, actor, key, uuid.NewString(), c)
			ch <- result{r, created, e}
		}()
	}
	a, b := <-ch, <-ch
	require.NoError(t, a.e)
	require.NoError(t, b.e)
	require.NotEqual(t, a.created, b.created)
	require.Equal(t, a.r, b.r)
	require.Equal(t, originalLines, c.Lines)
	require.Equal(t, "RECEIVED_PENDING_INSPECTION", a.r.Status)
	require.Equal(t, warehouse, a.r.WarehouseID)
	require.Equal(t, actor, a.r.ActorID)
	read, e := s.GoodsRead(ctx, registration.ID, warehouse, actor, uuid.NewString())
	require.NoError(t, e)
	require.Equal(t, a.r, *read.Receipt)
	_, _, e = s.GoodsReceive(ctx, registration.ID, warehouse, actor, uuid.NewString(), uuid.NewString(), c)
	require.ErrorIs(t, e, ErrConflict)
	_, _, e = s.GoodsReceive(ctx, registration.ID, warehouse, uuid.NewString(), key, uuid.NewString(), c)
	require.ErrorIs(t, e, ErrConflict)
	_, e = s.GoodsRead(ctx, registration.ID, uuid.NewString(), actor, uuid.NewString())
	require.ErrorIs(t, e, ErrGoodsForbidden)
	changed := c
	changed.Reason = "Changed"
	_, _, e = s.GoodsReceive(ctx, registration.ID, warehouse, actor, key, uuid.NewString(), changed)
	require.ErrorIs(t, e, ErrConflict)
	other, otherCommand := goodsFixture(t, s)
	_, _, e = s.GoodsReceive(ctx, other.ID, warehouse, actor, key, uuid.NewString(), otherCommand)
	require.ErrorIs(t, e, ErrConflict)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM inventory_return_goods_receipts`).Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM inventory_return_goods_access`).Scan(&count))
	require.Equal(t, 4, count)
	var physical, reserved int
	require.NoError(t, db.QueryRow(`SELECT physical_qty,reserved_qty FROM inventory_items WHERE sku='goods-stock-probe'`).Scan(&physical, &reserved))
	require.Equal(t, 17, physical)
	require.Equal(t, 3, reserved)
	for _, table := range []string{"batches", "stock_receipts", "stock_adjustments", "stock_reservations", "outbox_events"} {
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&count))
		if table == "outbox_events" {
			require.Equal(t, baseline[table], nonAuditOutbox(t, db), table)
			continue
		}
		require.Equal(t, baseline[table], count, table)
	}
	for _, table := range []string{"inventory_return_goods_receipts", "inventory_return_goods_access"} {
		_, e = db.Exec("DELETE FROM " + table)
		require.Error(t, e)
	}
	down, e := os.ReadFile("../../migrations/000011_return_goods_receipts.down.sql")
	require.NoError(t, e)
	_, e = db.Exec(string(down))
	require.Error(t, e)
	require.NoError(t, migrations.Verify(ctx, db))
	_, e = db.Exec(`ALTER TABLE inventory_return_goods_access DISABLE TRIGGER inventory_return_goods_access_guard`)
	require.NoError(t, e)
	require.Error(t, migrations.Verify(ctx, db))
}
func TestGoodsRejectsScopeMismatchAndRollsBackWithAuditFailure(t *testing.T) {
	db := inspectionDB(t)
	s := Store{db}
	ctx := context.Background()
	registration, c := goodsFixture(t, s)
	warehouse, actor := uuid.NewString(), uuid.NewString()
	for _, change := range []func(*GoodsCommand){func(v *GoodsCommand) { v.ScopeHash = strings.Repeat("b", 64) }, func(v *GoodsCommand) { v.Lines[0].Quantity = 3 }, func(v *GoodsCommand) { v.Lines[0].CaseLineID = uuid.NewString() }, func(v *GoodsCommand) { v.Lines = v.Lines[:1] }} {
		v := c
		v.Lines = append([]GoodsLine(nil), c.Lines...)
		change(&v)
		_, _, e := s.GoodsReceive(ctx, registration.ID, warehouse, actor, uuid.NewString(), uuid.NewString(), v)
		require.ErrorIs(t, e, ErrConflict)
	}
	_, e := db.Exec(`ALTER TABLE inventory_return_goods_access ADD CONSTRAINT simulate_failed_audit CHECK(false) NOT VALID`)
	require.NoError(t, e)
	_, _, e = s.GoodsReceive(ctx, registration.ID, warehouse, actor, uuid.NewString(), uuid.NewString(), c)
	require.Error(t, e)
	_, e = s.GoodsRead(ctx, registration.ID, warehouse, actor, uuid.NewString())
	require.Error(t, e)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM inventory_return_goods_receipts`).Scan(&count))
	require.Zero(t, count)
}
func TestGoodsNativeStaffHTTPAndExactScopedAuthority(t *testing.T) {
	db := inspectionDB(t)
	s := Store{db}
	registration, c := goodsFixture(t, s)
	warehouse, actor := uuid.NewString(), uuid.NewString()
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, e)
	o := GoodsOptions{true, warehouse, &key.PublicKey, "https://issuer.test/realm", "omama-api"}
	claims := func() jwt.MapClaims {
		return jwt.MapClaims{"iss": o.Issuer, "aud": []string{"other", o.Audience}, "sub": "warehouse-staff", "user_id": actor, "principal_type": "EMPLOYEE", "iat": time.Now().Add(-time.Minute).Unix(), "exp": time.Now().Add(time.Hour).Unix(), "permission_grants": []string{"RETURN_GOODS_VIEW#WAREHOUSE#" + warehouse, "RETURN_GOODS_RECEIVE#WAREHOUSE#" + warehouse, "ORDER_VIEW#BRANCH#BR-01", "OTHER#CHANNEL#WEB"}}
	}
	sign := func(v jwt.MapClaims) string {
		t.Helper()
		raw, e := jwt.NewWithClaims(jwt.SigningMethodRS256, v).SignedString(key)
		require.NoError(t, e)
		return raw
	}
	path := GoodsPath + registration.ID + "/goods-receipt"
	raw, _ := json.Marshal(c)
	call := func(method, target, token, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "goods-original-key-0001")
		if edit != nil {
			edit(r)
		}
		w := httptest.NewRecorder()
		GoodsHandler(s, o).ServeHTTP(w, r)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		var envelope map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
		if w.Code >= 400 {
			require.NotEmpty(t, envelope["requestId"])
		}
		return w
	}
	require.Equal(t, 401, call("GET", path, "", "", nil).Code)
	for _, tc := range []struct {
		edit func(jwt.MapClaims)
		code int
	}{
		{func(v jwt.MapClaims) { delete(v, "iat") }, 401}, {func(v jwt.MapClaims) { v["iss"] = "https://wrong.test" }, 401}, {func(v jwt.MapClaims) { v["aud"] = "wrong" }, 401}, {func(v jwt.MapClaims) { v["exp"] = time.Now().Add(-time.Hour).Unix() }, 401}, {func(v jwt.MapClaims) { v["iat"] = time.Now().Add(time.Hour).Unix() }, 401}, {func(v jwt.MapClaims) { v["nbf"] = time.Now().Add(time.Hour).Unix() }, 401},
		{func(v jwt.MapClaims) { v["principal_type"] = "CUSTOMER" }, 403}, {func(v jwt.MapClaims) { v["user_id"] = "invalid" }, 403}, {func(v jwt.MapClaims) {
			v["permission_grants"] = []string{"RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL", "INVENTORY_RECEIPT_CREATE#GLOBAL"}
		}, 403}, {func(v jwt.MapClaims) { v["permission_grants"] = []string{"RETURN_GOODS_VIEW#WAREHOUSE#wrong"} }, 403}, {func(v jwt.MapClaims) {
			delete(v, "permission_grants")
			v["permissions"] = []string{"RETURN_GOODS_VIEW"}
			v["realm_access"] = map[string]any{"roles": []string{"ADMIN"}}
		}, 403},
	} {
		v := claims()
		tc.edit(v)
		require.Equal(t, tc.code, call("GET", path, sign(v), "", nil).Code)
	}
	valid := sign(claims())
	require.Equal(t, 200, call("GET", path, valid, "", nil).Code)
	view := claims()
	view["permission_grants"] = []string{"RETURN_GOODS_VIEW#GLOBAL"}
	require.Equal(t, 403, call("POST", path, sign(view), string(raw), nil).Code)
	for _, bad := range []struct {
		method, target, body string
		code                 int
	}{{"GET", path + "?", "", 400}, {"GET", path + "?warehouse_id=spoof", "", 400}, {"GET", path, "{}", 400}, {"POST", path + "/retry", string(raw), 404}, {"PUT", path, string(raw), 405}, {"POST", path, "{}", 400}, {"POST", path, strings.Repeat(" ", 16385), 413}, {"POST", path, strings.Replace(string(raw), `"received_quantity":1`, `"received_quantity":1,"received_quantity":1`, 1), 400}, {"POST", path, strings.Replace(string(raw), `"reason":"Physical count verified"`, `"reason":"Physical count verified","actor_id":"spoof"`, 1), 400}} {
		require.Equal(t, bad.code, call(bad.method, bad.target, valid, bad.body, nil).Code)
	}
	require.Equal(t, 415, call("POST", path, valid, string(raw), func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }).Code)
	require.Equal(t, 400, call("POST", path, valid, string(raw), func(r *http.Request) { r.Header.Add("Idempotency-Key", "duplicate-original-key") }).Code)
	require.Equal(t, 401, call("GET", path, valid, "", func(r *http.Request) { r.Header.Add("Authorization", "Bearer duplicate") }).Code)
	created := call("POST", path, valid, string(raw), nil)
	require.Equal(t, 201, created.Code)
	require.NotContains(t, created.Body.String(), c.Reason)
	require.NotContains(t, created.Body.String(), "goods-original-key-0001")
	replay := call("POST", path, valid, string(raw), nil)
	require.Equal(t, 200, replay.Code)
	require.JSONEq(t, created.Body.String(), replay.Body.String())
	global := claims()
	global["permission_grants"] = []string{"RETURN_GOODS_VIEW#GLOBAL", "RETURN_GOODS_RECEIVE#GLOBAL"}
	require.Equal(t, 200, call("GET", path, sign(global), "", nil).Code)
	read := call("GET", path, valid, "", nil)
	require.Equal(t, 200, read.Code)
	require.Contains(t, read.Body.String(), "RECEIVED_PENDING_INSPECTION")
	o.Enabled = false
	require.Equal(t, 404, call("GET", path, valid, "", nil).Code)
}
func TestGoodsRejectsSignedDuplicateClaimsAndWeakKeys(t *testing.T) {
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, e)
	warehouse, actor := uuid.NewString(), uuid.NewString()
	o := GoodsOptions{true, warehouse, &key.PublicKey, "https://issuer.test/realm", "omama-api"}
	// Sign exact raw bytes, not a map, to reproduce ambiguous duplicate claim input.
	v := jwt.MapClaims{"iss": o.Issuer, "aud": o.Audience, "sub": "staff", "user_id": actor, "principal_type": "EMPLOYEE", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "permission_grants": []string{"RETURN_GOODS_VIEW#GLOBAL"}}
	raw, e := json.Marshal(v)
	require.NoError(t, e)
	r := httptest.NewRequest("GET", GoodsPath+uuid.NewString()+"/goods-receipt", nil)
	for _, payload := range []string{
		strings.Replace(string(raw), `"principal_type":"EMPLOYEE"`, `"principal_type":"CUSTOMER","principal_type":"EMPLOYEE"`, 1),
		strings.Replace(string(raw), `"principal_type":"EMPLOYEE"`, `"Principal_Type":"EMPLOYEE"`, 1),
	} {
		input := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + base64.RawURLEncoding.EncodeToString([]byte(payload))
		digest := sha256.Sum256([]byte(input))
		signature, e := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		require.NoError(t, e)
		r.Header.Set("Authorization", "Bearer "+input+"."+base64.RawURLEncoding.EncodeToString(signature))
		_, status := o.actor(r)
		require.Equal(t, 401, status)
	}
	weak, e := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, e)
	o.Key = &weak.PublicKey
	_, status := o.actor(r)
	require.Equal(t, 401, status)
}

func TestGoodsLostAcknowledgementReadAndOriginalReplayOverHTTP(t *testing.T) {
	db := inspectionDB(t)
	s := Store{db}
	registration, c := goodsFixture(t, s)
	warehouse, actor := uuid.NewString(), uuid.NewString()
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, e)
	o := GoodsOptions{true, warehouse, &key.PublicKey, "https://issuer.test/realm", "omama-api"}
	token, e := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": o.Issuer, "aud": o.Audience, "sub": "receiver", "user_id": actor, "principal_type": "EMPLOYEE", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "permission_grants": []string{"RETURN_GOODS_VIEW#GLOBAL", "RETURN_GOODS_RECEIVE#GLOBAL"}}).SignedString(key)
	require.NoError(t, e)
	h := GoodsHandler(s, o)
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && posts.Add(1) == 1 {
			retained := httptest.NewRecorder()
			h.ServeHTTP(retained, r)
			if retained.Code == 201 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(503)
				_, _ = w.Write([]byte(`{"code":"DEPENDENCY_UNAVAILABLE"}`))
				return
			}
			w.WriteHeader(retained.Code)
			_, _ = w.Write(retained.Body.Bytes())
			return
		}
		h.ServeHTTP(w, r)
	}))
	defer server.Close()
	raw, _ := json.Marshal(c)
	client := &http.Client{Timeout: 5 * time.Second}
	call := func(method, key string) (int, []byte) {
		t.Helper()
		var body io.Reader
		if method == "POST" {
			body = strings.NewReader(string(raw))
		}
		r, e := http.NewRequest(method, server.URL+GoodsPath+registration.ID+"/goods-receipt", body)
		require.NoError(t, e)
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		res, e := client.Do(r)
		require.NoError(t, e)
		defer res.Body.Close()
		data, e := io.ReadAll(res.Body)
		require.NoError(t, e)
		return res.StatusCode, data
	}
	code, _ := call("POST", "lost-ack-original-key-001")
	require.Equal(t, 503, code)
	code, data := call("GET", "")
	require.Equal(t, 200, code)
	var read struct {
		Data GoodsContext `json:"data"`
	}
	require.NoError(t, json.Unmarshal(data, &read))
	require.NotNil(t, read.Data.Receipt)
	code, data = call("POST", "lost-ack-original-key-001")
	require.Equal(t, 200, code)
	var replay struct {
		Data GoodsReceipt `json:"data"`
	}
	require.NoError(t, json.Unmarshal(data, &replay))
	require.Equal(t, *read.Data.Receipt, replay.Data)
	code, _ = call("POST", "replacement-key-000001")
	require.Equal(t, 409, code)
	require.Equal(t, int32(3), posts.Load())
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM inventory_return_goods_receipts`).Scan(&count))
	require.Equal(t, 1, count)
}
