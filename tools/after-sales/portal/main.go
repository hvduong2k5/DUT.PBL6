package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"dut-pbl6/inventory-service/qa-aftersales"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/repository/postgres"
	"github.com/omamx/care-service/internal/returns"
	"github.com/omamx/care-service/internal/shipping"
	"github.com/omamx/care-service/migrations"
	"github.com/omamx/order-service/qa-aftersales"
)

//go:embed page.html
var html string

func money(x int64) string {
	v := strconv.FormatInt(x, 10)
	for i := len(v) - 3; i > 0; i -= 3 {
		v = v[:i] + "." + v[i:]
	}
	return v + " ₫"
}

var page = template.Must(template.New("page").Funcs(template.FuncMap{
	"roles": func() map[string]string { return roles }, "label": func(x string) string { return labels[x] }, "money": money,
	"phases": func() []string { return []string{"Yêu cầu", "CSKH", "Kho", "Kế toán", "Hoàn tất"} },
	"reason": func(x string) string {
		return map[string]string{"DAMAGED": "Hàng hư hỏng", "WRONG_ITEM": "Giao sai hàng", "OTHER": "Lý do khác"}[x]
	},
}).Parse(html))

func check(stage string, e error) {
	if e == nil {
		return
	}
	report(stage, e)
	os.Exit(1)
}
func report(stage string, e error) {
	var p *pgconn.PgError
	if errors.As(e, &p) {
		log.Printf("%s SQL %s table %s constraint %s", stage, p.Code, p.TableName, p.ConstraintName)
		return
	}
	log.Printf("%s %T", stage, e)
}
func main() {
	ctx := context.Background()
	auth, e := loadAuth()
	check("accounts", e)
	orders, e := order.Open(ctx, os.Getenv("QA_KEY"))
	check("orders", e)
	stock, e := warehouse.Open(ctx, actorID("warehouse-scope-"+orders.Warehouse).String())
	check("inventory", e)
	db, e := pgxpool.New(ctx, "postgres://admin@/qa_care?host=/dbsocket&sslmode=disable")
	check("db", e)
	_, e = migrations.Apply(ctx, db)
	check("migrate", e)
	provider, e := returns.NewHTTPOrderClient(orders.Origin, os.Getenv("ORDER_CARE_RETURN_TOKEN"), nil)
	check("order provider", e)
	admission, e := returns.NewHTTPOrderAdmissionClient(orders.Origin, os.Getenv("ORDER_CARE_RETURN_ADMISSION_TOKEN"), nil)
	check("admission", e)
	ship, e := shipping.NewClient("http://pbl6-after-shipping:8012", os.Getenv("SHIPPING_INTERNAL_TOKEN"), nil)
	check("shipping", e)
	a := &app{auth: auth, db: db, orders: orders, care: returns.NewService(postgres.NewReturnRepository(db), provider, ship).WithAdmission(admission), stock: stock}
	check("exchange", a.initExchange(ctx))
	go a.reconcile()
	log.Print("QA portal ready")
	var handler http.Handler = a
	if os.Getenv("AFTERSALES_QA_KEY") != "" {
		handler = a.native()
	}
	srv := http.Server{Addr: ":8006", Handler: handler, ReadTimeout: 6 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 45 * time.Second}
	check("http", srv.ListenAndServe())
}
func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	if r.URL.Path != root || r.Host != "pbl.npanhbao.dev" {
		http.NotFound(w, r)
		return
	}
	post := r.Method == "POST"
	if post {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if r.Header.Get("Origin") != "https://"+r.Host || r.ParseForm() != nil {
			http.Error(w, "Phiên gửi không hợp lệ.", 403)
			return
		}
	} else if r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	s := a.auth.authenticate(w, r, a.orders.Owner)
	if s.Role == "" {
		v := view{}
		if post {
			w.WriteHeader(401)
			v.Error = "Phiên đã hết hạn hoặc thông tin đăng nhập chưa đúng."
		}
		render(w, v)
		return
	}
	act := r.PostForm.Get("action")
	if act == "login" || act == "logout" {
		http.Redirect(w, r, root, 303)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 18*time.Second)
	defer cancel()
	code := r.URL.Query().Get("order")
	if post {
		// Serialize transitions across replicas. Each service owns its commit and
		// replay key. A lost response is resolved by reloading the current stage.
		tx, e := a.db.Begin(ctx)
		if e != nil {
			w.WriteHeader(503)
			return
		}
		defer tx.Rollback(context.Background())
		if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(370115)"); e != nil {
			w.WriteHeader(503)
			return
		}
	}
	v, e := a.load(ctx, s, code)
	if errors.Is(e, denied) {
		http.Error(w, "Không tìm thấy đơn hàng.", 404)
		return
	}
	if e != nil {
		report("read", e)
		http.Error(w, "Chưa đọc được hồ sơ. Hãy tải lại.", 503)
		return
	}
	if post {
		if v.Stamp == "" || r.PostForm.Get("stage") != v.Stamp {
			v.Error = "Hồ sơ đã thay đổi. Vui lòng kiểm tra trạng thái mới."
			w.WriteHeader(409)
		} else if !v.Can(act) {
			http.Error(w, "Bạn không có quyền thực hiện thao tác này.", 403)
			return
		} else if e = a.act(ctx, v, r.PostForm); e != nil {
			report(v.Next, e)
			v.Error = "Không thể xác nhận. Kiểm tra số lượng, ghi chú và tải lại trạng thái trước khi thử lại."
			w.WriteHeader(422)
		} else {
			if act == "verify" || act == "receive" || act == "intact" || act == "damaged" || act == "uncertain" {
				if err := a.sync(ctx, v.Order); err != nil {
					report("settlement", err)
				}
			}
			http.Redirect(w, r, root+"?order="+v.Order.Code, 303)
			return
		}
	}
	if !post && s.Role == "buyer" && v.Stage.Role != "buyer" && v.Stage.Role != "" {
		w.Header().Set("Refresh", "15")
	}
	render(w, v)
}
func render(w http.ResponseWriter, v view) {
	if e := page.Execute(w, v); e != nil {
		log.Print(fmt.Sprintf("render %T", e))
	}
}
