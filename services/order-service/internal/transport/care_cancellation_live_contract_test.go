package transport

import (
	"context"
	"encoding/json"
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

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/omamx/order-service/internal/app"
	"github.com/omamx/order-service/internal/careprovider"
)

// Two Go processes with actual HTTP routers and separately owned PostgreSQL
// schemas. Only the transport fault switch and synthetic fixtures are test-owned;
// the command, proof validation and both persistence implementations are real.
func exerciseCareCancellationLiveContract(t *testing.T, s *app.Service, orderID, owner string) {
	t.Helper()
	var origin atomic.Value
	origin.Store("")
	var unavailable, loseAck atomic.Bool
	controlToken := uuid.NewString()
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	proofProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := origin.Load().(string)
		if unavailable.Load() || base == "" {
			w.WriteHeader(503)
			return
		}
		request, err := http.NewRequestWithContext(r.Context(), "GET", base+r.URL.RequestURI(), nil)
		if err != nil {
			w.WriteHeader(502)
			return
		}
		request.Header.Set("X-Internal-Token", r.Header.Get("X-Internal-Token"))
		response, err := client.Do(request)
		if err != nil {
			w.WriteHeader(502)
			return
		}
		defer response.Body.Close()
		w.Header().Set("Content-Type", response.Header.Get("Content-Type"))
		w.WriteHeader(response.StatusCode)
		_, _ = io.Copy(w, io.LimitReader(response.Body, 8192))
	}))
	defer proofProxy.Close()
	t.Setenv("ORDER_CARE_RETURN_CANCELLATIONS_ENABLED", "true")
	t.Setenv("ORDER_CARE_CANCELLATION_COMMAND_TOKEN", strings.Repeat("x", 32))
	t.Setenv("ORDER_CARE_CANCELLATION_PROOF_TOKEN", strings.Repeat("p", 32))
	t.Setenv("ORDER_CARE_HOLD_ORIGIN", proofProxy.URL)
	previous := s.CareHolds
	reader, err := careprovider.NewHoldClient(proofProxy.URL, strings.Repeat("h", 32), false)
	if err != nil {
		t.Fatal(err)
	}
	s.CareHolds = reader
	defer func() { s.CareHolds = previous }()
	router := chi.NewRouter()
	registerCareOwnership(router, s)
	router.Post("/contract-tests/cancellation-control", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Contract-Token") != controlToken {
			w.WriteHeader(401)
			return
		}
		var input struct {
			Origin      string `json:"origin"`
			Unavailable bool   `json:"unavailable"`
			LoseAck     bool   `json:"lose_ack"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 2048)).Decode(&input) != nil {
			w.WriteHeader(400)
			return
		}
		u, err := url.Parse(input.Origin)
		if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			w.WriteHeader(400)
			return
		}
		origin.Store(input.Origin)
		unavailable.Store(input.Unavailable)
		loseAck.Store(input.LoseAck)
		w.WriteHeader(204)
	})
	// Assertions run against Order's own store, never from Care's business code.
	router.Get("/contract-tests/cancellation-state/{caseID}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Contract-Token") != controlToken {
			w.WriteHeader(401)
			return
		}
		var active bool
		var state string
		var tombstones int
		id := chi.URLParam(r, "caseID")
		if err := s.DB.QueryRow(r.Context(), `SELECT has_active_case FROM orders WHERE id=$1`, orderID).Scan(&active); err != nil {
			w.WriteHeader(500)
			return
		}
		if err := s.DB.QueryRow(r.Context(), `SELECT COALESCE((SELECT state FROM core_care_return_admissions WHERE case_id=$1),'ABSENT'),(SELECT count(*) FROM core_care_return_cancellations WHERE case_id=$1)`, id).Scan(&state, &tombstones); err != nil {
			w.WriteHeader(500)
			return
		}
		write(w, 200, map[string]any{"active": active, "state": state, "tombstones": tombstones})
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/care-return-cancellations/") {
			out := httptest.NewRecorder()
			router.ServeHTTP(out, r)
			if out.Code == 200 && loseAck.CompareAndSwap(true, false) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(200)
				_, _ = w.Write([]byte(`{"data":`))
				return // Commit happened, receipt lost.
			}
			for key, values := range out.Header() {
				for _, value := range values {
					w.Header().Add(key, value)
				}
			}
			w.WriteHeader(out.Code)
			_, _ = w.Write(out.Body.Bytes())
			return
		}
		router.ServeHTTP(w, r)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-p", "1", "./internal/worker", "-run", "^TestOrderCancellationLiveContract$", "-count=1", "-v", "-timeout=70s")
	command.Dir = "../../../care-service"
	command.Env = append(os.Environ(), "CARE_TEST_DATABASE_URL="+os.Getenv("ORDER_CORE_TEST_DATABASE"), "CARE_ORDER_CANCELLATION_TEST_ORIGIN="+server.URL, "CARE_ORDER_CONTRACT_TEST_ORDER="+orderID, "CARE_ORDER_CONTRACT_TEST_OWNER="+owner, "CARE_ORDER_CANCELLATION_TEST_CONTROL="+controlToken)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("actual Care/Order cancellation contract: %v\n%s", err, output)
	}
	t.Logf("actual Care/Order cancellation contract:\n%s", output)
	var active bool
	var cancelled int
	if err := s.DB.QueryRow(ctx, `SELECT has_active_case,(SELECT count(*) FROM core_care_return_cancellations WHERE order_id=$1) FROM orders WHERE id=$1`, orderID).Scan(&active, &cancelled); err != nil || active || cancelled != 3 {
		t.Fatalf("final cancellation invariant active=%v cancellations=%d err=%v", active, cancelled, err)
	}
}
