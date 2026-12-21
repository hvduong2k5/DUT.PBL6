package loyalty

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errNoPoints = errors.New("no points earned")

// FromEnv is opt-in. Use a dedicated credential valid only on the earn listener.
func FromEnv() (*Publisher, error) {
	origin := os.Getenv("ORDER_LOYALTY_ORIGIN")
	if origin == "" {
		return nil, nil
	}
	u, err := url.Parse(origin)
	token := strings.TrimSpace(os.Getenv("LOYALTY_EARN_TOKEN"))
	policy := strings.TrimSpace(os.Getenv("ORDER_LOYALTY_POLICY_VERSION"))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || len(token) < 32 || policy == "" {
		return nil, errors.New("invalid loyalty delivery settings")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: os.Getenv("ORDER_PROMOTION_SERVER_NAME")}
	if file := os.Getenv("ORDER_PROMOTION_CA_FILE"); file != "" {
		pem, e := os.ReadFile(file)
		cfg.RootCAs = x509.NewCertPool()
		if e != nil || !cfg.RootCAs.AppendCertsFromPEM(pem) {
			return nil, errors.New("invalid loyalty CA")
		}
	}
	return &Publisher{Origin: origin, Token: token, Policy: policy, Transport: &http.Transport{TLSClientConfig: cfg, IdleConnTimeout: time.Minute}}, nil
}

// DeliverOne leases a row without holding a DB transaction across the HTTPS call.
// The attempt number fences stale workers. A lost acknowledgement retries with
// the same policy and order idempotency key even after a process restart.
func (p Publisher) DeliverOne(ctx context.Context, db *pgxpool.Pool) error {
	var order string
	var attempt int
	err := db.QueryRow(ctx, `UPDATE order_loyalty_deliveries SET
 attempts=attempts+1,policy_version=coalesce(policy_version,$1),
 available_at=now()+make_interval(secs=>least(3600,30*(1 << least(attempts,7))))
 WHERE order_id=(SELECT order_id FROM order_loyalty_deliveries
 WHERE done_at IS NULL AND available_at<=now()
 ORDER BY available_at,order_id LIMIT 1 FOR UPDATE SKIP LOCKED)
 RETURNING order_id,attempts,policy_version`, p.Policy).Scan(&order, &attempt, &p.Policy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	receipt, err := p.Publish(ctx, db, order)
	if err != nil && !errors.Is(err, errNoPoints) {
		return err
	}
	_, err = db.Exec(ctx, `UPDATE order_loyalty_deliveries SET done_at=now(),entry_id=NULLIF($3,'')::uuid,points=$4
 WHERE order_id=$1 AND done_at IS NULL AND attempts=$2`, order, attempt, receipt.Entry, receipt.Points)
	return err
}
