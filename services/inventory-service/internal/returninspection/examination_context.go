package returninspection

import (
	"context"
	"database/sql"
	"time"
)

type ExaminationContext struct {
	Version      string       `json:"contract_version"`
	Registration Receipt      `json:"registration"`
	WarehouseID  string       `json:"warehouse_id"`
	Lines        []Line       `json:"approved_lines"`
	Goods        GoodsReceipt `json:"goods_receipt"`
	Examination  *Examination `json:"examination"`
}

// One snapshot and audit transaction, not two independently observed custody/result reads.
func (s Store) ExaminationReadContext(ctx context.Context, request, warehouse, actor, trace string) (ExaminationContext, error) {
	if !UUID(request) || !UUID(warehouse) || !UUID(actor) || !UUID(trace) {
		return ExaminationContext{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return ExaminationContext{}, err
	}
	defer tx.Rollback()
	scope, registration, err := registeredGoods(ctx, tx, request)
	if err != nil {
		return ExaminationContext{}, err
	}
	g, _, _, err := retainedGoods(ctx, tx, request, warehouse, scope, registration)
	if err != nil {
		return ExaminationContext{}, err
	}
	if g == nil {
		return ExaminationContext{}, ErrConflict
	}
	result, _, _, err := retainedExamination(ctx, tx, request, warehouse, *g)
	if err != nil {
		return ExaminationContext{}, err
	}
	if err = examinationAudit(ctx, tx, request, warehouse, actor, "RETURN_EXAMINATION_READ", trace); err != nil {
		return ExaminationContext{}, err
	}
	if err = tx.Commit(); err != nil {
		return ExaminationContext{}, err
	}
	return ExaminationContext{"inventory-return-examination-context.v1", registration, warehouse, scope.Lines, *g, result}, nil
}
