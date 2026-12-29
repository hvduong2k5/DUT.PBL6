package loyalty

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDeliveryRequiresDedicatedTLSConfig(t *testing.T) {
	t.Setenv("ORDER_PROMOTION_CA_FILE", "")
	t.Setenv("LOYALTY_EARN_TOKEN", strings.Repeat("t", 32))
	t.Setenv("ORDER_LOYALTY_POLICY_VERSION", "v1")
	for _, origin := range []string{"http://promotion-service", "https://example.com/path", "https://example.com?redirect=true"} {
		t.Setenv("ORDER_LOYALTY_ORIGIN", origin)
		if _, err := FromEnv(); err == nil {
			t.Fatal(origin)
		}
	}
	t.Setenv("ORDER_LOYALTY_ORIGIN", "https://promotion-service:8443")
	if p, err := FromEnv(); err != nil || p.Transport == nil {
		t.Fatal(err)
	}
	t.Setenv("LOYALTY_EARN_TOKEN", "")
	if _, err := FromEnv(); err == nil {
		t.Fatal("missing credential")
	}
}

func TestWorkerRecoversAfterLostReceipt(t *testing.T) {
	dsn := os.Getenv("ORDER_CORE_TEST_DATABASE")
	if dsn == "" {
		t.Skip("requires PostgreSQL")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("test DB configuration")
	}
	cfg.MaxConns = 1
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`create temp table orders(id uuid primary key, customer_id uuid,cohort text,status text,payment_status text,stock_status text,has_active_case bool,operational_hold bool,subtotal int,merchandise_discount int,completion_due_at timestamptz);
 create temp table order_milestones(order_id uuid,kind text,decision_ref text,occurred_at timestamptz);
 create temp table core_lifecycle_facts(order_id uuid,delivered_at timestamptz);
 create temp table refunds(order_id uuid,budget_held bool,status text);
 create temp table core_care_return_admissions(order_id uuid,state text);
 set search_path=pg_temp;`)
	ddl, err := os.ReadFile("../../migrations/000022_loyalty_delivery.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	// PostgreSQL does not search temporary schemas for unqualified functions.
	exec(strings.ReplaceAll(string(ddl), "FUNCTION enqueue_order_loyalty()", "FUNCTION pg_temp.enqueue_order_loyalty()"))
	order := uuid.NewString()
	exec(`insert into orders values('` + order + `',gen_random_uuid(),'order-core-1','COMPLETED','CONFIRMED','COMMITTED',false,false,25000,5000,now()-interval '1 hour'),
 (gen_random_uuid(),null,'order-core-1','COMPLETED','CONFIRMED','COMMITTED',false,false,25000,0,now());
 insert into core_lifecycle_facts select id,now()-interval '169 hours' from orders;
 insert into order_milestones select id,'COMPLETED','decision',now() from orders;`)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Idempotency-Key") != "order-earn-"+order {
			t.Error("wrong key")
		}
		if calls == 1 {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte(`{"id":"` + uuid.NewString() + `","source_id":"` + order + `","entry_type":"PURCHASE_EARN","basis_amount_vnd":20000,"points_delta":200,"policy_version":"v1"}`))
	}))
	defer server.Close()
	p := Publisher{Origin: server.URL, Token: strings.Repeat("x", 32), Policy: "v1"}
	if err := p.DeliverOne(ctx, db); err == nil {
		t.Fatal("expected retry")
	}
	p.Policy = "v2"
	if err := p.DeliverOne(ctx, db); err != nil || calls != 1 {
		t.Fatal("lease not respected", err)
	}
	exec("update order_loyalty_deliveries set available_at=now()")
	for range 2 {
		if err := p.DeliverOne(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	var ok bool
	if err := db.QueryRow(ctx, "select count(*)=1 and bool_and(done_at is not null and attempts=2 and points=200) from order_loyalty_deliveries").Scan(&ok); err != nil || !ok || calls != 2 {
		t.Fatal("unexpected delivery", calls, err)
	}
}
