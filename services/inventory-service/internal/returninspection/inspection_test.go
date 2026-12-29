package returninspection

import (
	"bytes"
	"context"
	"database/sql"
	"dut-pbl6/inventory-service/migrations"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func scopeFixture() Request {
	return Request{"inventory-return-inspection-request.v1", uuid.NewString(), uuid.NewString(), 1, uuid.NewString(), uuid.NewString(), []Line{{uuid.NewString(), "line-1", "retail-label", 2}}}
}
// nonAuditOutbox counts outbox rows other than the shared audit export, which
// is the only allowed new row from these flows; stock/financial rows must stay
// untouched.
func nonAuditOutbox(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM outbox_events WHERE event_type <> 'vn.omama.audit.record.v1'`).Scan(&n))
	return n
}
func inspectionDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("INVENTORY_TEST_DB_URL")
	if dsn == "" {
		t.Skip("requires disposable INVENTORY_TEST_DB_URL")
	}
	admin, e := sql.Open("postgres", dsn)
	require.NoError(t, e)
	// Match the existing shared test fixture lock before schema-local migrations.
	// Otherwise parallel fresh schemas can race on the database-global extension.
	_, e = admin.Exec(`BEGIN; SELECT pg_advisory_xact_lock(2026112102); CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public; COMMIT`)
	require.NoError(t, e)
	schema := "inspection_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, e = admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema))
	require.NoError(t, e)
	u, e := url.Parse(dsn)
	require.NoError(t, e)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, e := sql.Open("postgres", u.String())
	require.NoError(t, e)
	db.SetMaxOpenConns(8)
	t.Cleanup(func() {
		db.Close()
		_, e := admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE")
		require.NoError(t, e)
		admin.Close()
	})
	require.NoError(t, migrations.Apply(context.Background(), db))
	require.NoError(t, migrations.Verify(context.Background(), db))
	return db
}
func TestScopeStrictValidationAndCanonicalHash(t *testing.T) {
	input := scopeFixture()
	raw, e := input.Canonical()
	require.NoError(t, e)
	_, e = Decode(raw)
	require.NoError(t, e)
	for _, bad := range []string{strings.Replace(string(raw), `"decision_version":1`, `"decision_version":1,"decision_version":1`, 1), strings.Replace(string(raw), `"approved_quantity":2`, `"approved_quantity":2,"Approved_quantity":2`, 1), strings.Replace(string(raw), `"sku":"retail-label"`, `"sku":null`, 1), strings.Replace(string(raw), `"approved_quantity":2`, `"approved_quantity":2147483648`, 1), string(raw) + `{}`, strings.Replace(string(raw), `"approved_quantity":2`, `"approved_quantity":0`, 1)} {
		_, e := Decode([]byte(bad))
		require.Error(t, e)
	}
	input.Lines = append(input.Lines, Line{uuid.NewString(), "line-2", "retail-2", 1})
	first, _ := input.Canonical()
	input.Lines[0], input.Lines[1] = input.Lines[1], input.Lines[0]
	second, _ := input.Canonical()
	require.Equal(t, Digest(first), Digest(second))
	for _, v := range []struct{ flag, addr, token string }{{"yes", "127.0.0.1:8013", strings.Repeat("t", 32)}, {"true", "8.8.8.8:8013", strings.Repeat("t", 32)}, {"true", "127.0.0.1:8013", "short"}} {
		_, e := Listener(v.flag, v.addr, v.token)
		require.Error(t, e)
	}
	_, e = Listener("false", "", "")
	require.NoError(t, e)
}
func TestJournalConcurrencyRetentionAndNoStockMutation(t *testing.T) {
	db := inspectionDB(t)
	ctx := context.Background()
	s := Store{db}
	input := scopeFixture()
	key := "original-inspection-key-1234"
	_, e := db.Exec(`INSERT INTO inventory_items(sku,physical_qty,reserved_qty) VALUES('stock-probe',17,3)`)
	require.NoError(t, e)
	type result struct {
		receipt Receipt
		created bool
		err     error
	}
	ch := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() { r, c, e := s.Register(ctx, input, key); ch <- result{r, c, e} }()
	}
	a, b := <-ch, <-ch
	require.NoError(t, a.err)
	require.NoError(t, b.err)
	require.Equal(t, a.receipt, b.receipt)
	require.NotEqual(t, a.created, b.created)
	read, e := s.Read(ctx, input.CaseID, input.DecisionID)
	require.NoError(t, e)
	require.Equal(t, a.receipt, read)
	changed := input
	changed.Lines = append([]Line(nil), input.Lines...)
	changed.Lines[0].Quantity = 1
	_, _, e = s.Register(ctx, changed, key)
	require.ErrorIs(t, e, ErrConflict)
	_, _, e = s.Register(ctx, input, "replacement-inspection-key")
	require.ErrorIs(t, e, ErrConflict)
	other := scopeFixture()
	_, _, e = s.Register(ctx, other, key)
	require.ErrorIs(t, e, ErrConflict)
	var physical, reserved int
	require.NoError(t, db.QueryRow(`SELECT physical_qty,reserved_qty FROM inventory_items WHERE sku='stock-probe'`).Scan(&physical, &reserved))
	require.Equal(t, 17, physical)
	require.Equal(t, 3, reserved)
	_, e = db.Exec(`DELETE FROM inventory_return_inspection_requests`)
	require.Error(t, e)
	_, e = db.Exec(`UPDATE inventory_return_inspection_requests SET payload='{}'`)
	require.Error(t, e)
	down, e := os.ReadFile("../../migrations/000010_return_inspection_requests.down.sql")
	require.NoError(t, e)
	_, e = db.Exec(string(down))
	require.Error(t, e)
	require.NoError(t, migrations.Verify(ctx, db))
	_, e = db.Exec(`ALTER TABLE inventory_return_inspection_requests DISABLE TRIGGER inventory_inspection_request_guard`)
	require.NoError(t, e)
	require.Error(t, migrations.Verify(ctx, db))
}
func TestPrivateHTTPIngressAndMinimalReceipt(t *testing.T) {
	db := inspectionDB(t)
	token := strings.Repeat("t", 32)
	server := httptest.NewServer(Handler(Store{db}, token))
	defer server.Close()
	raw, _ := scopeFixture().Canonical()
	call := func(method, path, auth, key, media, body string) *http.Response {
		t.Helper()
		r, e := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		require.NoError(t, e)
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		r.Header.Set("Content-Type", media)
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		res, e := http.DefaultClient.Do(r)
		require.NoError(t, e)
		t.Cleanup(func() { res.Body.Close() })
		require.Equal(t, "no-store", res.Header.Get("Cache-Control"))
		return res
	}
	for _, tc := range []struct {
		method, path, auth, key, media, body string
		code                                 int
	}{{"POST", Path, "", "original-key-123456", "application/json", string(raw), 401}, {"POST", Path + "?x=1", "Bearer " + token, "original-key-123456", "application/json", string(raw), 400}, {"POST", Path, "Bearer " + token, "", "application/json", string(raw), 400}, {"POST", Path, "Bearer " + token, "original-key-123456", "text/plain", string(raw), 415}, {"POST", Path, "Bearer " + token, "original-key-123456", "application/json", "{}", 400}, {"POST", Path, "Bearer " + token, "original-key-123456", "application/json", strings.Repeat(" ", 65537), 413}, {"GET", Path, "Bearer " + token, "", "application/json", "", 405}} {
		res := call(tc.method, tc.path, tc.auth, tc.key, tc.media, tc.body)
		require.Equal(t, tc.code, res.StatusCode)
	}
	res := call("POST", Path, "Bearer "+token, "original-key-123456", "application/json", string(raw))
	require.Equal(t, 201, res.StatusCode)
	var out struct {
		Data Receipt `json:"data"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&out))
	require.Equal(t, "REQUESTED", out.Data.Status)
	res = call("GET", Path+"/"+out.Data.CaseID+"/"+out.Data.DecisionID, "Bearer "+token, "", "application/json", "")
	require.Equal(t, 200, res.StatusCode)
	data, e := io.ReadAll(res.Body)
	require.NoError(t, e)
	require.NotContains(t, string(data), "retail-label")
	require.NotContains(t, string(data), "original-key-123456")
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM inventory_return_inspection_requests`).Scan(&count))
	require.Equal(t, 1, count)
	// The wire model must remain the same closed shape used by Care.
	require.NoError(t, UniqueJSON(bytes.TrimSpace(data)))
}
func TestCareInspectionConsumerContract(t *testing.T) {
	if os.Getenv("INVENTORY_CARE_CONTRACT_TEST") != "true" {
		t.Skip("explicit two-module contract opt-in required")
	}
	db := inspectionDB(t)
	token := strings.Repeat("i", 32)
	var custodyReads atomic.Int32
	peer := HandlerWithCustody(Store{db}, token, true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Test-only warehouse operation between two Care reads. No receiving route
		// or employee identity is added to the production service credential API.
		if strings.HasSuffix(r.URL.Path, "/custody") && custodyReads.Add(1) == 2 {
			var raw []byte
			var id string
			e := db.QueryRow(`SELECT request_id::text,payload FROM inventory_return_inspection_requests`).Scan(&id, &raw)
			if e != nil {
				t.Error(e)
				w.WriteHeader(500)
				return
			}
			scope, e := Decode(raw)
			if e != nil {
				t.Error(e)
				w.WriteHeader(500)
				return
			}
			canonical, _ := scope.Canonical()
			lines := make([]GoodsLine, len(scope.Lines))
			for i, l := range scope.Lines {
				lines[i] = GoodsLine{l.CaseLineID, l.Quantity}
			}
			_, _, e = (Store{db}).GoodsReceive(r.Context(), id, uuid.NewString(), uuid.NewString(), "test-warehouse-original-key", uuid.NewString(), GoodsCommand{Digest(canonical), lines, "Test-only physical count"})
			if e != nil {
				t.Error(e)
				w.WriteHeader(500)
				return
			}
		}
		peer.ServeHTTP(w, r)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-p", "1", "./internal/repository/postgres", "-run", "^TestInventoryInspectionLiveContract$", "-count=1", "-v", "-timeout=60s")
	command.Dir = "../../../care-service"
	command.Env = append(os.Environ(), "CARE_TEST_DATABASE_URL="+os.Getenv("INVENTORY_TEST_DB_URL"), "CARE_INVENTORY_INSPECTION_TEST_ORIGIN="+server.URL, "CARE_INVENTORY_INSPECTION_TEST_TOKEN="+token)
	output, e := command.CombinedOutput()
	require.NoError(t, e, string(output))
	t.Log(string(output))
	require.EqualValues(t, 2, custodyReads.Load())
	var receipts int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM inventory_return_goods_receipts`).Scan(&receipts))
	require.Equal(t, 1, receipts)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM inventory_return_inspection_requests`).Scan(&count))
	require.Equal(t, 1, count)
	for _, table := range []string{"inventory_items", "batches", "stock_adjustments", "stock_reservations", "outbox_events"} {
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&count))
		if table == "outbox_events" {
			require.Zero(t, nonAuditOutbox(t, db), table)
			continue
		}
		require.Zero(t, count, table)
	}
}
