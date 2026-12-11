package inspection

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestCustodyProjectionClosedScopeAndQuantities(t *testing.T) {
	scope := fixtureScope()
	raw, _ := scope.Canonical()
	at := time.Now().UTC().Add(-time.Second)
	valid := Custody{"inventory-return-custody.v1", Receipt{"inventory-return-inspection-receipt.v1", uuid.NewString(), scope.CaseID, scope.DecisionID, scope.DecisionVersion, scope.OrderID, scope.ShipmentID, Digest(raw), "REQUESTED", 1, at}, &CustodyReceipt{uuid.NewString(), uuid.NewString(), "RECEIVED_PENDING_INSPECTION", 1, []CustodyLine{{scope.Lines[0].CaseLineID, 1}}, at}}
	encode := func(v Custody) []byte {
		b, e := json.Marshal(map[string]any{"data": v})
		require.NoError(t, e)
		return b
	}
	_, e := decodeCustody(encode(valid), scope, Digest(raw))
	require.NoError(t, e)
	// Explicit zero shortages are valid when another approved line was received.
	partialScope := scope
	partialScope.Lines = append(append([]Line(nil), scope.Lines...), Line{uuid.NewString(), "line-2", "retail-2", 2})
	partialRaw, e := partialScope.Canonical()
	require.NoError(t, e)
	partial := valid
	partial.Registration.ScopeHash = Digest(partialRaw)
	partialReceipt := *valid.Receipt
	partialReceipt.Lines = append(append([]CustodyLine(nil), valid.Receipt.Lines...), CustodyLine{partialScope.Lines[1].CaseLineID, 0})
	partial.Receipt = &partialReceipt
	_, e = decodeCustody(encode(partial), partialScope, Digest(partialRaw))
	require.NoError(t, e)
	partial.Receipt.Lines[1] = partial.Receipt.Lines[0] // same count but duplicate identity
	_, e = decodeCustody(encode(partial), partialScope, Digest(partialRaw))
	require.ErrorIs(t, e, domain.ErrDependencyUnavailable)
	for _, mutate := range []func(*Custody){
		func(v *Custody) { v.Registration.CaseID = uuid.NewString() },
		func(v *Custody) { v.Registration.DecisionVersion++ },
		func(v *Custody) { v.Registration.ShipmentID = uuid.NewString() },
		func(v *Custody) { v.Registration.ScopeHash = strings.Repeat("0", 64) },
		func(v *Custody) { v.Receipt.Status = "INSPECTED" },
		func(v *Custody) { v.Receipt.Revision = 2 },
		func(v *Custody) { v.Receipt.ReceivedAt = time.Time{} },
		func(v *Custody) { v.Receipt.ReceivedAt = time.Now().Add(time.Hour) },
		func(v *Custody) { v.Receipt.WarehouseID = "WH-HUE" },
		func(v *Custody) { v.Receipt.Lines[0].Quantity = 2 },
		func(v *Custody) { v.Receipt.Lines[0].Quantity = -1 },
		func(v *Custody) { v.Receipt.Lines[0].Quantity = 0 },
		func(v *Custody) { v.Receipt.Lines[0].CaseLineID = uuid.NewString() },
		func(v *Custody) { v.Receipt.Lines = append(v.Receipt.Lines, v.Receipt.Lines[0]) },
	} {
		var copy Custody
		copyRaw, e := json.Marshal(valid)
		require.NoError(t, e)
		require.NoError(t, json.Unmarshal(copyRaw, &copy))
		mutate(&copy)
		_, e = decodeCustody(encode(copy), scope, Digest(raw))
		require.ErrorIs(t, e, domain.ErrDependencyUnavailable)
	}
	for _, bad := range []string{
		strings.Replace(string(encode(valid)), `"received_quantity":1`, `"received_quantity":null`, 1),
		strings.Replace(string(encode(valid)), `"received_quantity":1`, `"received_quantity":1,"Received_quantity":1`, 1),
		strings.Replace(string(encode(valid)), `"receipt_id":`, `"received_by":"private","receipt_id":`, 1),
		strings.Replace(string(encode(valid)), `"data":`, `"data":null,"data":`, 1),
		strings.Replace(string(encode(valid)), `"warehouse_id":`, `"reason":"private","warehouse_id":`, 1),
		strings.Replace(string(encode(valid)), `"registration":`, `"Registration":`, 1),
	} {
		_, e = decodeCustody([]byte(bad), scope, Digest(raw))
		require.ErrorIs(t, e, domain.ErrDependencyUnavailable)
	}
	valid.Receipt = nil
	out, e := decodeCustody(encode(valid), scope, Digest(raw))
	require.NoError(t, e)
	require.Nil(t, out.Receipt)
}

func TestCustodyHTTPBoundedReadOnlyAndNoRedirect(t *testing.T) {
	scope := fixtureScope()
	redirects := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirects++; w.WriteHeader(200) }))
	defer target.Close()
	mode := "missing"
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "GET", r.Method)
		require.Equal(t, Path+"/"+scope.CaseID+"/"+scope.DecisionID+"/custody", r.URL.Path)
		require.Equal(t, "Bearer "+strings.Repeat("i", 32), r.Header.Get("Authorization"))
		require.Empty(t, r.Header.Get("Cookie"))
		require.Empty(t, r.Header.Get("Idempotency-Key"))
		switch mode {
		case "missing":
			w.WriteHeader(404)
		case "redirect":
			http.Redirect(w, r, target.URL, 307)
		case "large":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(strings.Repeat(" ", 16385)))
		case "html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("private"))
		default:
			w.WriteHeader(503)
		}
	}))
	defer peer.Close()
	c, e := NewClient(peer.URL, strings.Repeat("i", 32), false, nil)
	require.NoError(t, e)
	_, e = c.Custody(context.Background(), scope)
	require.ErrorIs(t, e, domain.ErrNotFound)
	for _, m := range []string{"redirect", "large", "html", "down"} {
		mode = m
		_, e = c.Custody(context.Background(), scope)
		require.ErrorIs(t, e, domain.ErrDependencyUnavailable)
		require.NotContains(t, e.Error(), "private")
	}
	require.Zero(t, redirects)
}
