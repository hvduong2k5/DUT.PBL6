package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/promotion-service/internal/audit"
	"github.com/omamx/promotion-service/internal/domain"
)

type CouponInput struct {
	Code                      string
	DiscountType              domain.DiscountType
	DiscountValue             int64
	MaxDiscountAmount         *int64
	MinimumOrderAmount        int64
	MaxRedemptions            *int64
	MaxRedemptionsPerCustomer *int64
	StartsAt                  time.Time
	EndsAt                    time.Time
}

type AdminCoupon struct {
	domain.Coupon
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PublicCoupon struct {
	Code               string
	Title              string
	DiscountType       domain.DiscountType
	DiscountValue      int64
	MaxDiscountAmount  *int64
	MinimumOrderAmount int64
	EndsAt             time.Time
}

type CouponActor struct {
	ID   string
	Role string
}

type AdminCouponRepository struct{ pool *pgxpool.Pool }

func NewAdminCouponRepository(pool *pgxpool.Pool) *AdminCouponRepository {
	return &AdminCouponRepository{pool: pool}
}

func (r *AdminCouponRepository) Create(ctx context.Context, input CouponInput, actor CouponActor) (AdminCoupon, error) {
	input.Code = domain.NormalizeCode(input.Code)
	if err := validateCouponInput(input); err != nil {
		return AdminCoupon{}, err
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return AdminCoupon{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	coupon, err := scanAdminCoupon(tx.QueryRow(ctx, `INSERT INTO coupons
		(code,discount_type,discount_value,max_discount_amount,minimum_order_amount,max_redemptions,max_redemptions_per_customer,starts_at,ends_at,status)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'DRAFT')
		RETURNING id::text,code,discount_type,discount_value,max_discount_amount,minimum_order_amount,max_redemptions,max_redemptions_per_customer,starts_at,ends_at,status,created_at,updated_at`,
		input.Code, input.DiscountType, input.DiscountValue, input.MaxDiscountAmount, input.MinimumOrderAmount,
		input.MaxRedemptions, input.MaxRedemptionsPerCustomer, input.StartsAt, input.EndsAt))
	if err != nil {
		if uniqueViolation(err) {
			return AdminCoupon{}, domain.ErrCouponCodeConflict
		}
		return AdminCoupon{}, err
	}
	if err := writeAdminAudit(ctx, tx, actor, "COUPON_CREATED", coupon.ID, nil, coupon); err != nil {
		return AdminCoupon{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminCoupon{}, err
	}
	return coupon, nil
}

func (r *AdminCouponRepository) UpdateDraft(ctx context.Context, id string, input CouponInput, actor CouponActor) (AdminCoupon, error) {
	input.Code = domain.NormalizeCode(input.Code)
	if err := validateCouponInput(input); err != nil {
		return AdminCoupon{}, err
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return AdminCoupon{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	before, err := scanAdminCoupon(tx.QueryRow(ctx, `SELECT id::text,code,discount_type,discount_value,max_discount_amount,minimum_order_amount,max_redemptions,max_redemptions_per_customer,starts_at,ends_at,status,created_at,updated_at FROM coupons WHERE id=$1::uuid FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminCoupon{}, domain.ErrVoucherNotFound
	}
	if err != nil {
		return AdminCoupon{}, err
	}
	if before.Status != "DRAFT" {
		return AdminCoupon{}, domain.ErrCouponImmutable
	}
	after, err := scanAdminCoupon(tx.QueryRow(ctx, `UPDATE coupons SET code=$2,discount_type=$3,discount_value=$4,max_discount_amount=$5,minimum_order_amount=$6,max_redemptions=$7,max_redemptions_per_customer=$8,starts_at=$9,ends_at=$10,updated_at=now()
		WHERE id=$1::uuid AND status='DRAFT'
		RETURNING id::text,code,discount_type,discount_value,max_discount_amount,minimum_order_amount,max_redemptions,max_redemptions_per_customer,starts_at,ends_at,status,created_at,updated_at`,
		id, input.Code, input.DiscountType, input.DiscountValue, input.MaxDiscountAmount, input.MinimumOrderAmount,
		input.MaxRedemptions, input.MaxRedemptionsPerCustomer, input.StartsAt, input.EndsAt))
	if err != nil {
		if uniqueViolation(err) {
			return AdminCoupon{}, domain.ErrCouponCodeConflict
		}
		return AdminCoupon{}, err
	}
	if err := writeAdminAudit(ctx, tx, actor, "COUPON_DRAFT_UPDATED", id, before, after); err != nil {
		return AdminCoupon{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminCoupon{}, err
	}
	return after, nil
}

func (r *AdminCouponRepository) List(ctx context.Context, limit, offset int) ([]AdminCoupon, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text,code,discount_type,discount_value,max_discount_amount,minimum_order_amount,max_redemptions,max_redemptions_per_customer,starts_at,ends_at,status,created_at,updated_at
		FROM coupons ORDER BY created_at DESC,id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]AdminCoupon, 0)
	for rows.Next() {
		coupon, err := scanAdminCoupon(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, coupon)
	}
	return result, rows.Err()
}

func (r *AdminCouponRepository) ListActive(ctx context.Context, limit, offset int) ([]AdminCoupon, error) {
	rows, err := r.pool.Query(ctx, `SELECT c.id::text,c.code,c.discount_type,c.discount_value,c.max_discount_amount,c.minimum_order_amount,c.max_redemptions,c.max_redemptions_per_customer,c.starts_at,c.ends_at,c.status,c.created_at,c.updated_at
		FROM coupons c
		WHERE c.assigned_customer_id IS NULL
		AND c.status='ACTIVE' AND c.starts_at<=clock_timestamp() AND c.ends_at>clock_timestamp()
		AND (c.max_redemptions IS NULL OR
			(SELECT count(*) FROM voucher_usage u WHERE u.coupon_id=c.id) +
			(SELECT count(*) FROM voucher_holds h WHERE h.coupon_id=c.id AND h.state='HELD' AND h.expires_at>clock_timestamp()) < c.max_redemptions)
		ORDER BY c.starts_at,c.code LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]AdminCoupon, 0)
	for rows.Next() {
		coupon, err := scanAdminCoupon(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, coupon)
	}
	return result, rows.Err()
}

func (r *AdminCouponRepository) ListPublicActive(ctx context.Context, search string, limit, offset int) ([]PublicCoupon, error) {
	rows, err := r.pool.Query(ctx, `SELECT c.code,COALESCE(NULLIF(p.name,''),c.code),c.discount_type,c.discount_value,
		c.max_discount_amount,c.minimum_order_amount,c.ends_at
		FROM coupons c LEFT JOIN promotions p ON p.id=c.promotion_id
		WHERE c.assigned_customer_id IS NULL
		AND c.status='ACTIVE' AND c.starts_at<=clock_timestamp() AND c.ends_at>clock_timestamp()
		AND (c.max_redemptions IS NULL OR
			(SELECT count(*) FROM voucher_usage u WHERE u.coupon_id=c.id) +
			(SELECT count(*) FROM voucher_holds h WHERE h.coupon_id=c.id AND h.state='HELD' AND h.expires_at>clock_timestamp()) < c.max_redemptions)
		AND ($1='' OR strpos(lower(c.code),lower($1))>0 OR strpos(lower(COALESCE(p.name,'')),lower($1))>0)
		ORDER BY c.starts_at,c.code LIMIT $2 OFFSET $3`, search, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]PublicCoupon, 0)
	for rows.Next() {
		var coupon PublicCoupon
		var discountType string
		if err := rows.Scan(&coupon.Code, &coupon.Title, &discountType, &coupon.DiscountValue,
			&coupon.MaxDiscountAmount, &coupon.MinimumOrderAmount, &coupon.EndsAt); err != nil {
			return nil, err
		}
		coupon.DiscountType = domain.DiscountType(discountType)
		result = append(result, coupon)
	}
	return result, rows.Err()
}

func (r *AdminCouponRepository) Publish(ctx context.Context, id string, actor CouponActor) (AdminCoupon, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return AdminCoupon{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	before, err := scanAdminCoupon(tx.QueryRow(ctx, `SELECT id::text,code,discount_type,discount_value,max_discount_amount,minimum_order_amount,max_redemptions,max_redemptions_per_customer,starts_at,ends_at,status,created_at,updated_at FROM coupons WHERE id=$1::uuid FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminCoupon{}, domain.ErrVoucherNotFound
	}
	if err != nil {
		return AdminCoupon{}, err
	}
	var dbNow time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&dbNow); err != nil {
		return AdminCoupon{}, err
	}
	if before.Status == "ACTIVE" || before.Status == "SCHEDULED" {
		if !dbNow.Before(before.EndsAt) {
			return AdminCoupon{}, domain.ErrVoucherExpired
		}
		if err := tx.Commit(ctx); err != nil {
			return AdminCoupon{}, err
		}
		return before, nil
	}
	if before.Status != "DRAFT" && before.Status != "PAUSED" {
		return AdminCoupon{}, domain.ErrCouponStateConflict
	}
	if !dbNow.Before(before.EndsAt) {
		return AdminCoupon{}, domain.ErrVoucherExpired
	}
	newStatus := "ACTIVE"
	if before.StartsAt.After(dbNow) {
		newStatus = "SCHEDULED"
	}
	after, err := scanAdminCoupon(tx.QueryRow(ctx, `UPDATE coupons SET status=$2,updated_at=clock_timestamp() WHERE id=$1::uuid
		RETURNING id::text,code,discount_type,discount_value,max_discount_amount,minimum_order_amount,max_redemptions,max_redemptions_per_customer,starts_at,ends_at,status,created_at,updated_at`, id, newStatus))
	if err != nil {
		return AdminCoupon{}, err
	}
	action := "COUPON_PUBLISHED"
	if before.Status == "PAUSED" {
		action = "COUPON_REACTIVATED"
	}
	if err := writeAdminAudit(ctx, tx, actor, action, id, before, after); err != nil {
		return AdminCoupon{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminCoupon{}, err
	}
	return after, nil
}

func (r *AdminCouponRepository) Pause(ctx context.Context, id, reason string, actor CouponActor) (AdminCoupon, error) {
	if strings.TrimSpace(reason) == "" || len(strings.TrimSpace(reason)) > 500 {
		return AdminCoupon{}, domain.ErrCouponConfigInvalid
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return AdminCoupon{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	before, err := scanAdminCoupon(tx.QueryRow(ctx, `SELECT id::text,code,discount_type,discount_value,max_discount_amount,minimum_order_amount,max_redemptions,max_redemptions_per_customer,starts_at,ends_at,status,created_at,updated_at FROM coupons WHERE id=$1::uuid FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminCoupon{}, domain.ErrVoucherNotFound
	}
	if err != nil {
		return AdminCoupon{}, err
	}
	var dbNow time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&dbNow); err != nil {
		return AdminCoupon{}, err
	}
	if before.Status == "PAUSED" {
		if err := tx.Commit(ctx); err != nil {
			return AdminCoupon{}, err
		}
		return before, nil
	}
	if before.Status != "ACTIVE" && before.Status != "SCHEDULED" {
		return AdminCoupon{}, domain.ErrCouponStateConflict
	}
	if !dbNow.Before(before.EndsAt) {
		return AdminCoupon{}, domain.ErrVoucherExpired
	}
	after, err := scanAdminCoupon(tx.QueryRow(ctx, `UPDATE coupons SET status='PAUSED',updated_at=clock_timestamp() WHERE id=$1::uuid
		RETURNING id::text,code,discount_type,discount_value,max_discount_amount,minimum_order_amount,max_redemptions,max_redemptions_per_customer,starts_at,ends_at,status,created_at,updated_at`, id))
	if err != nil {
		return AdminCoupon{}, err
	}
	auditAfter := map[string]any{"coupon": after, "reason": strings.TrimSpace(reason)}
	if err := writeAdminAudit(ctx, tx, actor, "COUPON_PAUSED", id, before, auditAfter); err != nil {
		return AdminCoupon{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminCoupon{}, err
	}
	return after, nil
}

func (r *AdminCouponRepository) AdvanceLifecycle(ctx context.Context) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	actor := CouponActor{ID: "promotion-lifecycle", Role: "SYSTEM"}
	activateRows, err := tx.Query(ctx, `WITH due AS (
		SELECT id FROM coupons WHERE status='SCHEDULED' AND starts_at<=clock_timestamp() AND ends_at>clock_timestamp() FOR UPDATE SKIP LOCKED
	) UPDATE coupons c SET status='ACTIVE',updated_at=clock_timestamp() FROM due WHERE c.id=due.id
	RETURNING c.id::text,c.code,c.discount_type,c.discount_value,c.max_discount_amount,c.minimum_order_amount,c.max_redemptions,c.max_redemptions_per_customer,c.starts_at,c.ends_at,c.status,c.created_at,c.updated_at`)
	if err != nil {
		return err
	}
	var activated []AdminCoupon
	for activateRows.Next() {
		coupon, scanErr := scanAdminCoupon(activateRows)
		if scanErr != nil {
			activateRows.Close()
			return scanErr
		}
		activated = append(activated, coupon)
	}
	if err := activateRows.Err(); err != nil {
		activateRows.Close()
		return err
	}
	activateRows.Close()
	for _, coupon := range activated {
		before := map[string]string{"status": "SCHEDULED"}
		if err := writeAdminAudit(ctx, tx, actor, "COUPON_AUTO_ACTIVATED", coupon.ID, before, coupon); err != nil {
			return err
		}
	}
	endRows, err := tx.Query(ctx, `WITH due AS (
		SELECT id,status AS previous_status FROM coupons WHERE status IN ('ACTIVE','SCHEDULED','PAUSED') AND ends_at<=clock_timestamp() FOR UPDATE SKIP LOCKED
	) UPDATE coupons c SET status='ENDED',updated_at=clock_timestamp() FROM due WHERE c.id=due.id
	RETURNING c.id::text,c.code,c.discount_type,c.discount_value,c.max_discount_amount,c.minimum_order_amount,c.max_redemptions,c.max_redemptions_per_customer,c.starts_at,c.ends_at,c.status,c.created_at,c.updated_at,due.previous_status`)
	if err != nil {
		return err
	}
	type endedCoupon struct {
		coupon         AdminCoupon
		previousStatus string
	}
	var ended []endedCoupon
	for endRows.Next() {
		coupon, previousStatus, scanErr := scanAdminCouponWithPreviousStatus(endRows)
		if scanErr != nil {
			endRows.Close()
			return scanErr
		}
		ended = append(ended, endedCoupon{coupon: coupon, previousStatus: previousStatus})
	}
	if err := endRows.Err(); err != nil {
		endRows.Close()
		return err
	}
	endRows.Close()
	for _, item := range ended {
		before := map[string]string{"status": item.previousStatus}
		if err := writeAdminAudit(ctx, tx, actor, "COUPON_AUTO_ENDED", item.coupon.ID, before, item.coupon); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func scanAdminCouponWithPreviousStatus(row interface{ Scan(...any) error }) (AdminCoupon, string, error) {
	var coupon AdminCoupon
	var discountType, previousStatus string
	err := row.Scan(&coupon.ID, &coupon.Code, &discountType, &coupon.DiscountValue, &coupon.MaxDiscountAmount,
		&coupon.MinimumOrderAmount, &coupon.MaxRedemptions, &coupon.MaxRedemptionsPerCustomer,
		&coupon.StartsAt, &coupon.EndsAt, &coupon.Status, &coupon.CreatedAt, &coupon.UpdatedAt, &previousStatus)
	coupon.DiscountType = domain.DiscountType(discountType)
	return coupon, previousStatus, err
}

func scanAdminCoupon(row interface{ Scan(...any) error }) (AdminCoupon, error) {
	var coupon AdminCoupon
	var discountType string
	err := row.Scan(&coupon.ID, &coupon.Code, &discountType, &coupon.DiscountValue, &coupon.MaxDiscountAmount,
		&coupon.MinimumOrderAmount, &coupon.MaxRedemptions, &coupon.MaxRedemptionsPerCustomer,
		&coupon.StartsAt, &coupon.EndsAt, &coupon.Status, &coupon.CreatedAt, &coupon.UpdatedAt)
	coupon.DiscountType = domain.DiscountType(discountType)
	return coupon, err
}

func validateCouponInput(input CouponInput) error {
	if len(input.Code) < 3 || len(input.Code) > 64 || input.StartsAt.IsZero() || input.EndsAt.IsZero() || !input.EndsAt.After(input.StartsAt) || input.MinimumOrderAmount < 0 {
		return domain.ErrCouponConfigInvalid
	}
	for _, character := range input.Code {
		if !((character >= 'A' && character <= 'Z') || (character >= '0' && character <= '9') || character == '_' || character == '-') {
			return domain.ErrCouponConfigInvalid
		}
	}
	switch input.DiscountType {
	case domain.DiscountFixedAmount:
		if input.DiscountValue <= 0 {
			return domain.ErrCouponConfigInvalid
		}
	case domain.DiscountPercentage:
		if input.DiscountValue < 1 || input.DiscountValue > 100 {
			return domain.ErrCouponConfigInvalid
		}
	case domain.DiscountFreeShipping:
		if input.DiscountValue != 0 {
			return domain.ErrCouponConfigInvalid
		}
	default:
		return domain.ErrCouponConfigInvalid
	}
	if input.MaxDiscountAmount != nil && *input.MaxDiscountAmount <= 0 {
		return domain.ErrCouponConfigInvalid
	}
	if input.MaxRedemptions != nil && *input.MaxRedemptions <= 0 || input.MaxRedemptionsPerCustomer != nil && *input.MaxRedemptionsPerCustomer <= 0 {
		return domain.ErrCouponConfigInvalid
	}
	if input.MaxRedemptions != nil && input.MaxRedemptionsPerCustomer != nil && *input.MaxRedemptionsPerCustomer > *input.MaxRedemptions {
		return domain.ErrCouponConfigInvalid
	}
	return nil
}

func writeAdminAudit(ctx context.Context, tx pgx.Tx, actor CouponActor, action, id string, before, after any) error {
	var beforeJSON, afterJSON []byte
	var err error
	if before != nil {
		beforeJSON, err = json.Marshal(before)
		if err != nil {
			return err
		}
	}
	if after != nil {
		afterJSON, err = json.Marshal(after)
		if err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO promotion_admin_audit(actor_id,actor_role,action,resource_type,resource_id,before_state,after_state) VALUES($1,$2,$3,'COUPON',$4,$5,$6)`, strings.TrimSpace(actor.ID), strings.ToUpper(actor.Role), action, id, beforeJSON, afterJSON)
	if err != nil {
		return err
	}
	// Export the admin change to the Audit Plane in the same transaction.
	return audit.Record(ctx, tx, audit.Entry{
		EntityType: "COUPON",
		EntityID:   id,
		ActorID:    strings.TrimSpace(actor.ID),
		ActorRole:  strings.ToUpper(actor.Role),
		Action:     action,
		Outcome:    "SUCCESS",
		Details:    map[string]any{"coupon_id": id, "admin_action": action},
	})
}

func uniqueViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	return errors.As(err, &pgErr) && pgErr.SQLState() == "23505"
}
