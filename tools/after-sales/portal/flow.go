package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"dut-pbl6/inventory-service/qa-aftersales"
	"github.com/omamx/care-service/internal/returns"
	"github.com/omamx/order-service/qa-aftersales"
)

type app struct {
	auth   *auth
	db     *pgxpool.Pool
	orders *order.Store
	care   *returns.Service
	stock  warehouse.Store
}

var invalid = errors.New("invalid form")
var denied = errors.New("forbidden")

type step struct {
	Title, Role string
	Actions     []string
	Phase       int
}

var steps = map[string]step{
	"pack":      {"Chờ kho đóng gói hàng thay thế", "warehouse", []string{"pack"}, 3},
	"dispatch":  {"Đã đóng gói hàng thay thế", "warehouse", []string{"dispatch"}, 3},
	"confirm":   {"Đã gửi hàng thay thế", "buyer", []string{"confirm"}, 3},
	"exchanged": {"Đã nhận hàng thay thế", "", nil, 4},
	"create":    {"Chọn sản phẩm cần hỗ trợ", "buyer", []string{"create"}, 0},
	"expired":   {"Đã hết hạn gửi yêu cầu 48 giờ", "", nil, 0},
	"review":    {"Đã gửi yêu cầu", "care", []string{"review", "ask"}, 1},
	"more":      {"Cần bổ sung thông tin", "buyer", []string{"more"}, 1},
	"decide":    {"Đang xem xét", "lead", []string{"allow", "reject", "ask", "waive"}, 1},
	"reject":    {"Yêu cầu bị từ chối", "care", []string{"close"}, 1},
	"closed":    {"Đã đóng yêu cầu bị từ chối", "", nil, 1},
	"pickup":    {"Đã duyệt · Chờ tạo vận đơn trả hàng", "care", []string{"pickup"}, 2},
	"receive":   {"Chờ kho nhận hàng", "warehouse", []string{"receive"}, 2},
	"inspect":   {"Kho đã nhận · Chờ kiểm tra", "warehouse", []string{"intact", "damaged", "uncertain"}, 2},
	"hold":      {"Tạm dừng để xác minh", "", nil, 2},
	"approve":   {"Chờ duyệt khoản hoàn", "approver", []string{"approve"}, 3},
	"accept":    {"Đã duyệt khoản hoàn", "accounting", []string{"accept"}, 3},
	"claim":     {"Kế toán đã tiếp nhận", "accounting", []string{"claim"}, 3},
	"start":     {"Đã phân công kế toán", "accounting", []string{"start"}, 3},
	"issue":     {"Đang hoàn tiền", "control", []string{"issue"}, 3},
	"attach":    {"Chờ đính kèm chứng từ", "accounting", []string{"attach"}, 3},
	"verify":    {"Chờ đối soát độc lập", "control", []string{"verify"}, 3},
	"done":      {"Đã hoàn tiền", "", nil, 4},
}
var labels = map[string]string{"pack": "Đóng gói đúng SKU", "dispatch": "Gửi hàng thay thế (mô phỏng)", "confirm": "Tôi đã nhận hàng thay thế", "create": "Gửi yêu cầu", "review": "Tiếp nhận", "ask": "Yêu cầu bổ sung", "more": "Gửi bổ sung", "waive": "Duyệt hoàn không thu hồi hàng", "allow": "Duyệt số lượng đã chọn", "reject": "Từ chối", "close": "Đóng hồ sơ", "pickup": "Thử tạo lại vận đơn", "receive": "Xác nhận đã nhận đủ", "intact": "Nguyên vẹn", "damaged": "Hư hỏng", "uncertain": "Chưa xác định", "approve": "Duyệt khoản hoàn", "accept": "Tiếp nhận khoản hoàn", "claim": "Nhận xử lý", "start": "Bắt đầu hoàn mô phỏng", "issue": "Tạo chứng từ QA", "attach": "Đính kèm chứng từ", "verify": "Xác nhận đã hoàn mô phỏng"}

type view struct {
	Exchange                                  bool
	Tracking                                  string
	Session                                   session
	Order                                     order.Order
	Case                                      returns.Case
	Next, Question, Result, Key, Error, Stamp string
	Stage                                     step
	Total                                     int64
	Approved                                  map[uuid.UUID]int
	Orders                                    []order.Order
	Statuses                                  map[string]string
	link                                      order.Link
	scope                                     []byte
	inspection                                warehouse.State
	payment                                   order.Progress
}

func (v view) Can(action string) bool {
	if action == "waive" {
		return !v.Exchange && v.Next == "decide" && v.Session.Role == "exception"
	}
	if v.Session.Role != v.Stage.Role {
		return false
	}
	for _, x := range v.Stage.Actions {
		if x == action {
			return true
		}
	}
	return false
}
func (a *app) load(ctx context.Context, s session, code string) (view, error) {
	v := view{Session: s, Key: uuid.NewString(), Statuses: map[string]string{}, Approved: map[uuid.UUID]int{}}
	if s.Role == "other" {
		if code != "" {
			return v, denied
		}
		return v, nil
	}
	if s.Role == "buyer" && s.Actor != a.orders.Owner {
		return v, denied
	}
	rows, e := a.db.Query(ctx, "SELECT order_id,status FROM return_cases WHERE customer_id=$1", a.orders.Owner)
	if e != nil {
		return v, e
	}
	for rows.Next() {
		var id, status string
		if e = rows.Scan(&id, &status); e != nil {
			rows.Close()
			return v, e
		}
		v.Statuses[id] = status
	}
	if rows.Err() != nil {
		return v, rows.Err()
	}
	for _, o := range a.orders.Orders {
		if s.Role != "buyer" && v.Statuses[o.ID] == "" {
			continue
		}
		v.Orders = append(v.Orders, o)
		if code == o.Code || (code == "" && v.Order.ID == "") {
			v.Order = o
		}
	}
	if v.Order.ID == "" {
		if code != "" {
			return v, denied
		}
		return v, nil
	}
	v.Next, e = a.next(ctx, &v)
	if e != nil {
		return v, e
	}
	var ok bool
	if v.Stage, ok = steps[v.Next]; !ok {
		return v, invalid
	}
	v.Stamp = fmt.Sprintf("%s-%s-%d-%s", v.Order.Code, v.Case.ID, v.Case.Version, v.Next)
	return v, nil
}
func (a *app) next(ctx context.Context, v *view) (string, error) {
	var id uuid.UUID
	e := a.db.QueryRow(ctx, "SELECT id FROM return_cases WHERE customer_id=$1 AND order_id=$2 ORDER BY created_at DESC LIMIT 1", a.orders.Owner, v.Order.ID).Scan(&id)
	if errors.Is(e, pgx.ErrNoRows) {
		if time.Since(v.Order.Delivered) > 48*time.Hour {
			return "expired", nil
		}
		return "create", nil
	}
	if e != nil {
		return "", e
	}
	c, e := a.care.GetOwned(ctx, a.orders.Owner, id)
	if e != nil {
		return "", e
	}
	if c.OrderID != v.Order.ID {
		return "", denied
	}
	v.Case = c
	if e = a.readChoice(ctx, v); e != nil {
		return "", e
	}
	for _, l := range c.Lines {
		v.Total += l.RefundableCeiling
	}
	switch c.Status {
	case "REQUESTED":
		return "review", nil
	case "NEEDS_INFORMATION":
		e = a.db.QueryRow(ctx, "SELECT reason FROM return_status_history WHERE return_case_id=$1 AND to_status='NEEDS_INFORMATION' ORDER BY created_at DESC LIMIT 1", id).Scan(&v.Question)
		return "more", e
	case "REVIEWING":
		return "decide", nil
	case "REJECTED":
		return "reject", nil
	case "COMPLETED":
		if v.Exchange {
			if c.Decision == nil || v.Tracking == "" {
				return "", invalid
			}
			for _, l := range c.Decision.Lines {
				v.Approved[l.ReturnCaseLineID] = l.ApprovedQuantity
			}
			return "exchanged", nil
		}
		if c.Decision == nil {
			return "", invalid
		}
		for _, l := range c.Decision.Lines {
			v.Approved[l.ReturnCaseLineID] = l.ApprovedQuantity
		}
		e = a.db.QueryRow(ctx, `SELECT approved_amount_minor FROM refund_obligations WHERE return_case_id=$1 AND return_decision_id=$2 AND status='SUCCEEDED' AND order_id=$3 AND currency='VND' AND completed_at IS NOT NULL`, id, c.Decision.ID, c.OrderID).Scan(&v.Total)
		if e != nil || v.Total != c.Decision.ApprovedTotalMinor {
			return "", invalid
		}
		if c.Decision.ReturnRequired {
			v.Result = "Đã kiểm tra · Cách ly tại kho"
		}
		return "done", nil
	case "CLOSED":
		return "closed", nil
	case "APPROVED", "PARTIALLY_APPROVED", "IN_FULFILLMENT":
	default:
		return "", invalid
	}
	d := c.Decision
	if d == nil || d.Currency != "VND" || d.ApprovedTotalMinor <= 0 || d.ApprovedTotalMinor > v.Total {
		return "", invalid
	}
	v.Total = d.ApprovedTotalMinor
	for _, l := range d.Lines {
		v.Approved[l.ReturnCaseLineID] = l.ApprovedQuantity
	}
	v.link = order.Link{Order: c.OrderID, Case: id.String(), Decision: d.ID.String(), Amount: v.Total}
	if d.ReturnRequired {
		if c.ReverseShipmentID == "" {
			return "pickup", nil
		}
		r, e := returns.ApprovedInspectionScope(c)
		if e != nil {
			return "", e
		}
		v.scope, e = r.Canonical()
		if e != nil {
			return "", e
		}
		st, e := a.stock.Step(ctx, v.scope, actorID("projection").String(), "", "", "")
		if e != nil {
			return "", e
		}
		v.inspection = st
		v.Result = st.Result
		if st.Next != "approve" {
			return st.Next, nil
		}
		v.link.Inspection = st.Inspection
		if v.Exchange {
			return a.exchangeStage(ctx, v)
		}
	} else {
		if v.Exchange || d.ReasonCode != "QA_WAIVE" {
			return "", invalid
		}
		v.link.Inspection = "not-required"
	}
	p, e := a.orders.Progress(ctx, v.link)
	v.payment = p
	return p.Next, e
}
func (a *app) act(ctx context.Context, v view, f url.Values) error {
	action := f.Get("action")
	if !v.Can(action) {
		return denied
	}
	key := f.Get("key")
	note := strings.TrimSpace(f.Get("note"))
	if _, e := uuid.Parse(key); e != nil || note == "" || len(note) > 1000 {
		return invalid
	}
	s := v.Session
	c := v.Case
	req := uuid.NewString()
	switch action {
	case "pack", "dispatch", "confirm":
		return a.replace(ctx, v, action, key, note)
	case "create":
		in := returns.CreateInput{ActorID: s.Actor, OrderID: v.Order.ID, Resolution: "RETURN_AND_REFUND", ReasonCode: f.Get("reason"), CustomerNote: note, IdempotencyKey: key, RequestID: req}
		if in.ReasonCode != "DAMAGED" && in.ReasonCode != "WRONG_ITEM" && in.ReasonCode != "OTHER" {
			return invalid
		}
		for _, l := range v.Order.Items {
			q, e := strconv.Atoi(f.Get(l.LineID))
			if e != nil || q < 0 || int64(q) > l.Quantity {
				return invalid
			}
			if q > 0 {
				in.Lines = append(in.Lines, returns.RequestedLine{OrderLineID: l.LineID, Quantity: q})
			}
		}
		if len(in.Lines) == 0 {
			return invalid
		}
		if e := a.saveChoice(ctx, v, &in, f.Get("kind")); e != nil {
			return e
		}
		_, _, e := a.care.Create(ctx, in)
		return e
	case "more":
		_, _, e := a.care.Supplement(ctx, returns.SupplementInput{ActorID: s.Actor, CaseID: c.ID, ExpectedVersion: c.Version, Message: note, IdempotencyKey: key, RequestID: req})
		return e
	case "review", "waive", "allow", "reject", "ask", "close":
		in := returns.ActionInput{ActorID: s.Actor, CaseID: c.ID, ExpectedVersion: c.Version, Note: note, RequestID: req, IdempotencyKey: key, Action: map[string]string{"review": "START_REVIEW", "allow": "DECIDE", "waive": "DECIDE", "reject": "DECIDE", "ask": "REQUEST_INFORMATION", "close": "CLOSE_REJECTED"}[action], ReasonCode: "QA_REVIEW"}
		if in.Action == "DECIDE" {
			in.ReturnRequired = action == "allow"
			if action == "waive" {
				in.ReasonCode = "QA_WAIVE"
			}
			total := 0
			for _, l := range c.Lines {
				q := 0
				if action == "allow" || action == "waive" {
					var e error
					q, e = strconv.Atoi(f.Get(l.ID.String()))
					if e != nil || q < 0 || q > l.RequestedQuantity {
						return invalid
					}
				}
				total += q
				in.Lines = append(in.Lines, returns.DecisionLineInput{ReturnCaseLineID: l.ID, ApprovedQuantity: q, ApprovedAmountMinor: int64(q) * l.RefundableUnitCeiling})
			}
			if total == 0 && action != "reject" {
				return invalid
			}
		}
		_, _, e := a.care.Action(ctx, in)
		return e
	case "pickup":
		return a.care.RecoverReversePickup(ctx, c.ID, c.Decision.ID)
	case "receive", "intact", "damaged", "uncertain":
		_, e := a.stock.Step(ctx, v.scope, s.Actor.String(), action, key, note)
		return e
	default:
		if !finance(s.Role) {
			return denied
		}
		return a.orders.Act(ctx, v.link, action, s.Actor.String(), key, note, s.At)
	}
}
