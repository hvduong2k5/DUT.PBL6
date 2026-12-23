package returninspection

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCustodyReadOnlyProjectionAndGate(t *testing.T) {
	db := inspectionDB(t)
	store := Store{db}
	ctx := context.Background()
	registration, command := goodsFixture(t, store)
	path := Path + "/" + registration.CaseID + "/" + registration.DecisionID + "/custody"
	token := strings.Repeat("i", 32)
	for _, tc := range []struct {
		enabled                  bool
		method, path, auth, body string
		status                   int
	}{
		{false, "GET", path, "Bearer " + token, "", 404},
		{true, "GET", path, "", "", 401},
		{true, "POST", path, "Bearer " + token, "", 405},
		{true, "GET", path + "?", "Bearer " + token, "", 400},
		{true, "GET", path, "Bearer " + token, "{}", 400},
		{true, "GET", strings.Replace(path, "custody", "%63ustody", 1), "Bearer " + token, "", 404},
		{true, "GET", path, "Bearer " + token, "", 200},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Authorization", tc.auth)
		w := httptest.NewRecorder()
		HandlerWithCustody(store, token, tc.enabled).ServeHTTP(w, r)
		require.Equal(t, tc.status, w.Code)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		require.Empty(t, w.Header().Get("Location"))
	}
	before, e := store.ReadCustody(ctx, registration.CaseID, registration.DecisionID)
	require.NoError(t, e)
	require.Nil(t, before.Receipt)
	warehouse, actor := uuid.NewString(), uuid.NewString()
	received, _, e := store.GoodsReceive(ctx, registration.ID, warehouse, actor, "original-custody-key", uuid.NewString(), command)
	require.NoError(t, e)
	after, e := store.ReadCustody(ctx, registration.CaseID, registration.DecisionID)
	require.NoError(t, e)
	require.Equal(t, registration, after.Registration)
	require.Equal(t, received.ID, after.Receipt.ID)
	require.Equal(t, received.Lines, after.Receipt.Lines)
	raw, e := json.Marshal(after)
	require.NoError(t, e)
	for _, private := range []string{actor, command.Reason, "received_by", "command_hash", "key_hash", "original-custody-key"} {
		require.NotContains(t, string(raw), private)
	}
	_, e = store.ReadCustody(ctx, registration.CaseID, uuid.NewString())
	require.ErrorIs(t, e, ErrNotFound)
	var count int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM inventory_return_goods_access`).Scan(&count))
	require.Equal(t, 1, count) // only the actual employee receive audit, no fabricated staff read
	for _, table := range []string{"inventory_items", "batches", "stock_receipts", "stock_adjustments", "stock_reservations", "outbox_events"} {
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+table).Scan(&count))
		if table == "outbox_events" {
			require.Zero(t, nonAuditOutbox(t, db), table)
			continue
		}
		require.Zero(t, count, table)
	}
}
