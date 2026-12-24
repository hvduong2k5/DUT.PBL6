package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/order-service/internal/domain/core"
)

type ReviewLine struct {
	ID  string `json:"order_line_id"`
	SKU string `json:"sku_code"`
}

// CareReviewLines exposes purchase evidence only. LoadOrderTx authenticates
// the snapshot and matches DeliveredAt against the original lifecycle fact.
func (s *Service) CareReviewLines(ctx context.Context, order, principal uuid.UUID) ([]ReviewLine, error) {
	if s.Payment == nil || s.Payment.Store == nil || s.DB == nil {
		return nil, errors.New("review proof unavailable")
	}
	tx, err := s.DB.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	a, err := s.Payment.Store.LoadOrderTx(ctx, tx, order.String(), "customer:"+principal.String())
	if errors.Is(err, pgx.ErrNoRows) {
		return []ReviewLine{}, nil
	}
	if err != nil {
		return nil, err
	}
	lines := verifiedReviewLines(a.Snapshot().Data(), a.Record(), principal, time.Now().UTC())
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return lines, nil
}

func verifiedReviewLines(snapshot core.SnapshotInput, record core.StateRecord, principal uuid.UUID, now time.Time) []ReviewLine {
	lines := []ReviewLine{}
	// Delivery is historical. Later refunds, holds and payment changes cannot revoke it.
	delivered := record.Fulfillment.DeliveredAt
	if principal == uuid.Nil || record.Owner.Kind != "CUSTOMER" || record.Owner.PrincipalID != principal.String() ||
		snapshot.Channel != "D2C_WEB" || delivered.IsZero() || delivered.After(now) {
		return lines
	}
	for _, item := range snapshot.Items {
		lines = append(lines, ReviewLine{ID: item.LineID, SKU: item.SKU})
	}
	return lines
}
