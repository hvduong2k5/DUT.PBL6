// Package loyalty publishes earned merchandise value only after Order completion.
package loyalty

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Reader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Publisher struct {
	Origin, Token, Policy string
	Transport             http.RoundTripper
}

type command struct {
	Customer string `json:"customer_id"`
	Amount   int64  `json:"eligible_amount_vnd"`
	Decision string `json:"completion_decision_id"`
	Policy   string `json:"policy_version"`
}

type Result struct {
	Entry  string `json:"id"`
	Source string `json:"source_id"`
	Type   string `json:"entry_type"`
	Basis  int64  `json:"basis_amount_vnd"`
	Points int64  `json:"points_delta"`
	Policy string `json:"policy_version"`
	Replay bool   `json:"-"`
}

// Publish can be retried with the same order ID after a timeout. Only the
// completion milestone supplies the decision. Never accept client totals.
func (p Publisher) Publish(ctx context.Context, db Reader, order string) (Result, error) {
	id, err := uuid.Parse(order)
	if err != nil || id == uuid.Nil || id.String() != order {
		return Result{}, errors.New("invalid order")
	}
	var cmd command
	cmd.Policy = p.Policy
	err = db.QueryRow(ctx, `SELECT o.customer_id::text, m.decision_ref, o.subtotal-o.merchandise_discount
 FROM orders o
 JOIN order_milestones m ON m.order_id=o.id AND m.kind='COMPLETED'
 JOIN core_lifecycle_facts f ON f.order_id=o.id
 WHERE o.id=$1 AND o.cohort='order-core-1' AND o.status='COMPLETED'
 AND o.customer_id IS NOT NULL AND o.payment_status='CONFIRMED' AND o.stock_status='COMMITTED'
 AND NOT o.has_active_case AND NOT o.operational_hold
 AND m.occurred_at BETWEEN o.completion_due_at AND clock_timestamp()
 AND m.occurred_at >= f.delivered_at + interval '48 hours'
 AND NOT EXISTS (SELECT FROM refunds r WHERE r.order_id=o.id AND (r.budget_held OR r.status='SUCCEEDED'))
 AND NOT EXISTS (SELECT FROM core_care_return_admissions a WHERE a.order_id=o.id AND a.state='PENDING')`, order).Scan(&cmd.Customer, &cmd.Decision, &cmd.Amount)
	if err != nil {
		return Result{}, err
	}
	return p.send(ctx, order, cmd)
}

func (p Publisher) send(ctx context.Context, order string, cmd command) (Result, error) {
	u, err := url.Parse(p.Origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && u.Hostname() == "127.0.0.1")) ||
		len(strings.TrimSpace(p.Token)) < 32 || cmd.Policy == "" || cmd.Customer == "" || cmd.Decision == "" || cmd.Amount <= 0 {
		return Result{}, errors.New("invalid loyalty configuration or completion")
	}
	body, err := json.Marshal(cmd)
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Origin+"/internal/v1/loyalty/order-completions/"+order+"/earn", bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", p.Token)
	req.Header.Set("Idempotency-Key", "order-earn-"+order)
	client := http.Client{Transport: p.Transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnprocessableEntity {
		var envelope struct{ Error struct{ Code string } }
		if json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&envelope) == nil && envelope.Error.Code == "NO_POINTS_EARNED" {
			return Result{}, errNoPoints
		}
	}
	if resp.StatusCode != 201 && resp.StatusCode != 200 {
		return Result{}, fmt.Errorf("promotion returned HTTP %d", resp.StatusCode)
	}
	var result Result
	if json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&result) != nil || result.Entry == "" || result.Source != order ||
		result.Type != "PURCHASE_EARN" || result.Policy != cmd.Policy || result.Basis != cmd.Amount || result.Points <= 0 {
		return Result{}, errors.New("unmatched loyalty receipt")
	}
	result.Replay = resp.StatusCode == 200
	return result, nil
}
