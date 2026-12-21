package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
)

// This listener is reachable only over the private QA network. Next verifies
// OIDC and live IAM scope first. Never accept role names or payment amounts
// from a form. Map the one QA buyer to the encrypted order fixture owner.
func (a *app) native() http.Handler {
	secret := os.Getenv("AFTERSALES_QA_KEY")
	ids := map[string]string{}
	if len(secret) < 32 || json.Unmarshal([]byte(os.Getenv("AFTERSALES_QA_IDS")), &ids) != nil || len(ids) == 0 {
		panic("invalid QA integration config")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.URL.Path != "/native" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-QA-Secret")), []byte(secret)) != 1 {
			w.WriteHeader(404)
			return
		}
		id := r.Header.Get("X-QA-Principal")
		actor, e := uuid.Parse(id)
		role := ids[id]
		if e != nil || roles[role] == "" {
			w.WriteHeader(403)
			return
		}
		s := session{Role: role, Actor: actor}
		if role == "buyer" {
			s.Actor = a.orders.Owner
		}
		ctx, cancel := context.WithTimeout(r.Context(), 18*time.Second)
		defer cancel()
		post := r.Method == "POST"
		if post {
			r.Body = http.MaxBytesReader(w, r.Body, 8192)
			if r.ParseForm() != nil {
				w.WriteHeader(400)
				return
			}
			tx, err := a.db.Begin(ctx)
			if err != nil {
				w.WriteHeader(503)
				return
			}
			defer tx.Rollback(context.Background())
			if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(370115)"); err != nil {
				w.WriteHeader(503)
				return
			}
		} else if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		v, e := a.load(ctx, s, r.URL.Query().Get("order"))
		if errors.Is(e, denied) {
			w.WriteHeader(404)
			return
		}
		if e != nil {
			report("load", e)
			w.WriteHeader(503)
			return
		}
		if !post {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(nativeView(v))
			return
		}
		f := r.PostForm
		if v.Stamp == "" || f.Get("stage") != v.Stamp {
			w.WriteHeader(409)
			return
		}
		if !v.Can(f.Get("action")) {
			w.WriteHeader(403)
			return
		}
		if finance(role) {
			now := time.Now()
			tick := now.Unix() / 30
			if a.auth.last[role] >= tick || subtle.ConstantTimeCompare([]byte(otp(a.auth.accounts[role].OTP, tick)), []byte(f.Get("otp"))) != 1 {
				w.WriteHeader(401)
				return
			}
			a.auth.last[role] = tick
			v.Session.At = now
		}
		if e = a.act(ctx, v, f); e != nil {
			report(v.Next, e)
			w.WriteHeader(422)
			return
		}
		switch v.Next {
		case "receive", "inspect", "verify":
			if e = a.sync(ctx, v.Order); e != nil {
				report("sync", e)
			}
		}
		w.WriteHeader(204)
	})
}
func nativeView(v view) map[string]any {
	type row = map[string]any
	orders, lines, actions := []row{}, []row{}, []row{}
	for _, o := range v.Orders {
		orders = append(orders, row{"code": o.Code, "requested": v.Statuses[o.ID] != "", "expires": o.Delivered.Add(48 * time.Hour).In(time.FixedZone("ICT", 7*3600)).Format("15:04 02/01/2006")})
	}
	messages := []string{}
	for _, m := range v.Case.Supplements {
		messages = append(messages, m.Message)
	}
	for _, k := range v.Stage.Actions {
		if v.Can(k) {
			actions = append(actions, row{"id": k, "label": labels[k]})
		}
	}
	decision := ""
	if v.Case.Decision != nil {
		decision = v.Case.Decision.Reason
	}
	names := map[string]string{"MX-GION-500G": "Mè xửng giòn 500 g", "OCOP-TRA-200G": "Trà 200 g"}
	for _, l := range v.Order.Items {
		name := names[l.SKU]
		if name == "" {
			name = l.Name
		}
		item := row{"id": l.LineID, "name": name, "sku": l.SKU, "qty": l.Quantity, "price": l.UnitPrice}
		if v.Case.Code == "" {
			lines = append(lines, item)
			continue
		}
		for _, c := range v.Case.Lines {
			if c.OrderLineID != l.LineID {
				continue
			}
			item["id"] = c.ID.String()
			item["requested"] = c.RequestedQuantity
			item["approved"] = v.Approved[c.ID]
			lines = append(lines, item)
		}
	}
	total := v.Total
	if v.Exchange || v.Next == "reject" || v.Next == "closed" {
		total = 0
	}
	handler := roles[v.Stage.Role]
	if v.Can("waive") {
		handler = roles["exception"]
	}
	return row{"orders": orders, "code": v.Order.Code, "caseCode": v.Case.Code, "next": v.Next, "title": v.Stage.Title, "phase": v.Stage.Phase, "handler": handler, "role": roles[v.Session.Role], "note": v.Case.CustomerNote, "question": v.Question, "messages": messages, "decision": decision, "result": v.Result, "total": total, "exchange": v.Exchange, "tracking": v.Tracking, "lines": lines, "actions": actions, "stamp": v.Stamp, "key": v.Key, "otp": finance(v.Session.Role)}
}
