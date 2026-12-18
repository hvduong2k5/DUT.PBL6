package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
)

// No private intent JSON is loaded or decoded. Both local ownership and the
// requested order are scoped in SQL, including the committed-case join.
func (r *ReturnRepository) CustomerIntakeHistory(ctx context.Context, customer uuid.UUID, order string, after uuid.UUID) (domain.CustomerIntakeHistory, error) {
	id, err := uuid.Parse(order)
	if customer == uuid.Nil || err != nil || id == uuid.Nil || id.String() != order {
		return domain.CustomerIntakeHistory{}, domain.ErrInvalidArgument
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.CustomerIntakeHistory{}, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err = tx.Exec(ctx, `SET LOCAL statement_timeout='5s'`); err != nil {
		return domain.CustomerIntakeHistory{}, err
	}
	result := domain.CustomerIntakeHistory{ContractVersion: "care-customer-intakes.v1", OrderID: order, OrderAdmissionState: "NOT_QUERIED", Items: []domain.CustomerIntakeObservation{}}
	if err = tx.QueryRow(ctx, `SELECT transaction_timestamp()`).Scan(&result.ObservedAt); err != nil {
		return domain.CustomerIntakeHistory{}, err
	}
	rows, err := tx.Query(ctx, `SELECT i.case_id,i.created_at,c.id IS NOT NULL,x.case_id IS NOT NULL,
   (i.payload #>> '{Case,customer_id}')=i.customer_id::text
    AND (i.payload #>> '{Case,case_id}')=i.case_id::text
    AND (i.payload #>> '{OrderContext,customer_id}')=i.customer_id::text
    AND (i.payload #>> '{OrderContext,order_id}')=$2,
   c.id IS NULL OR (c.customer_id=$1 AND c.order_id=$2)
 FROM return_create_intents i
 LEFT JOIN return_cases c ON c.id=i.case_id
 LEFT JOIN return_intake_cancellations x ON x.case_id=i.case_id
 WHERE i.customer_id=$1 AND i.payload #>> '{Case,order_id}'=$2
  AND ($3::uuid='00000000-0000-0000-0000-000000000000' OR i.case_id>$3)
 ORDER BY i.case_id LIMIT $4`, customer, order, after, domain.CustomerIntakePageSize+1)
	if err != nil {
		return domain.CustomerIntakeHistory{}, err
	}
	for rows.Next() {
		var item domain.CustomerIntakeObservation
		var committed, cancelled bool
		var validIntent *bool
		var validCase bool
		if err = rows.Scan(&item.IntakeID, &item.CreatedAt, &committed, &cancelled, &validIntent, &validCase); err != nil {
			rows.Close()
			return domain.CustomerIntakeHistory{}, err
		}
		if validIntent == nil || !*validIntent || !validCase || committed && cancelled {
			rows.Close()
			return domain.CustomerIntakeHistory{}, domain.ErrDependencyUnavailable
		}
		item.LocalState = "PENDING_LOCAL"
		if cancelled {
			item.LocalState = "CANCELLED_LOCAL"
		}
		if committed {
			item.LocalState = "CASE_COMMITTED"
			caseID := item.IntakeID
			item.CaseID = &caseID
		}
		result.Items = append(result.Items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return domain.CustomerIntakeHistory{}, err
	}
	if len(result.Items) > domain.CustomerIntakePageSize {
		result.HasMore = true
		result.Items = result.Items[:domain.CustomerIntakePageSize]
		last := result.Items[len(result.Items)-1].IntakeID
		result.NextAfterIntakeID = &last
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.CustomerIntakeHistory{}, err
	}
	return result, nil
}
