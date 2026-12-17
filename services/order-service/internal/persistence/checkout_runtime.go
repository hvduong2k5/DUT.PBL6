package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/order-service/internal/domain"
	"github.com/omamx/order-service/internal/domain/core"
	"time"
)

// AcceptedCheckout is encrypted admission evidence, not a public request body.
type AcceptedCheckout struct {
	Terms                  core.SnapshotInput             `json:"terms"`
	QuoteExpires           time.Time                      `json:"quote_expires_at"`
	ShippingQuoteSelection *domain.ShippingQuoteSelection `json:"shipping_quote_selection,omitempty"`
}
type CheckoutSource interface {
	Revalidate(context.Context, core.SnapshotInput, *domain.ShippingQuoteSelection) error
}

var ErrTermsChanged = errors.New("CHECKOUT_TERMS_CHANGED")

type CheckoutInventory interface {
	Lookup(context.Context, core.SnapshotInput, string) (core.ResourceProof, error)
	Reserve(context.Context, core.SnapshotInput, string) (core.ResourceProof, error)
	Commit(context.Context, core.SnapshotInput, core.ResourceProof, string) (core.ResourceProof, error)
	Release(context.Context, core.SnapshotInput, core.ResourceProof, string) (core.ResourceProof, error)
}
type CheckoutRuntime struct {
	Store     *Store
	Source    CheckoutSource
	Inventory CheckoutInventory
	Promotion CheckoutPromotion
}
type CheckoutPromotion interface {
	Hold(context.Context, core.SnapshotInput) (*core.VoucherTerms, error)
	Release(context.Context, core.SnapshotInput) error
	Finalize(context.Context, core.SnapshotInput) (core.VoucherDecision, error)
}
type checkoutWork struct {
	LeaseFence
	Operation, Planned, Scope, Stage, Workflow, Method string
	Input, Canonical                                   []byte
	Accepted                                           time.Time
	Deadline                                           *time.Time
	Attempts                                           int
}

func (r *CheckoutRuntime) claim(ctx context.Context) (w checkoutWork, e error) {
	w.Owner = uuid.NewString()
	e = r.Store.db.QueryRow(ctx, `WITH pick AS(SELECT j.id FROM jobs j JOIN workflows f ON f.id=j.workflow_id WHERE j.cohort=$1 AND f.kind='CHECKOUT' AND f.state<>'COMPLETED' AND ((j.status IN ('READY','RETRY_WAIT') AND j.run_after<=clock_timestamp()) OR(j.status='LEASED' AND j.lease_until<clock_timestamp())) ORDER BY j.run_after,j.id FOR UPDATE OF j SKIP LOCKED LIMIT 1) UPDATE jobs j SET status='LEASED',lease_owner=$2,lease_epoch=j.lease_epoch+1,lease_until=clock_timestamp()+interval '30 seconds',attempts=j.attempts+1 FROM pick,workflows f,checkout_operations c WHERE j.id=pick.id AND f.id=j.workflow_id AND c.id=f.aggregate_id RETURNING j.id,j.lease_epoch,f.id,c.id,c.planned_order_id,c.scope,c.stage,c.input_cipher,c.canonical_cipher,c.accepted_at,c.payment_method,j.attempts,f.stage_deadline`, Cohort, w.Owner).Scan(&w.JobID, &w.Epoch, &w.Workflow, &w.Operation, &w.Planned, &w.Scope, &w.Stage, &w.Input, &w.Canonical, &w.Accepted, &w.Method, &w.Attempts, &w.Deadline)
	return
}
func (r *CheckoutRuntime) fenced(ctx context.Context, w checkoutWork, fn func(pgx.Tx) error) error {
	return r.Store.runner.Do(ctx, func(tx pgx.Tx) error {
		var id string
		if e := tx.QueryRow(ctx, "SELECT id FROM checkout_operations WHERE id=$1 AND cohort=$2 FOR UPDATE", w.Operation, Cohort).Scan(&id); e != nil {
			return e
		}
		tag, e := tx.Exec(ctx, "UPDATE jobs SET lease_until=clock_timestamp()+interval '30 seconds' WHERE id=$1 AND lease_owner=$2 AND lease_epoch=$3 AND lease_until>clock_timestamp() AND status='LEASED'", w.JobID, w.Owner, w.Epoch)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return ErrLease
		}
		return fn(tx)
	})
}

// stageDeadlineExceeded reports whether the per-stage execution budget
// (E_DEADLINE: 15 minutes per stage, design 13) has run out. A nil deadline
// (workflows created before deadlines were recorded) never expires here.
func stageDeadlineExceeded(deadline *time.Time, now time.Time) bool {
	return deadline != nil && !now.Before(*deadline)
}

// ensureReconcileTx creates the RESOURCE_RECONCILE successor obligation for a
// parked checkout operation (Registry13: a parked mutation must hand its
// obligation to a reconciliation job that re-queries the remote resource with
// the original key). The job key is stable across generations because it names
// the remote effect identity. If a previous generation already finished
// (DONE/PARKED) — park, reconcile, resume, park again — the obligation is
// rearmed under a fresh workflow generation instead of being dropped; the
// sealed input is unchanged because it is bound to the job id, not the
// generation. Runs inside the caller's tx.
func (r *CheckoutRuntime) ensureReconcileTx(ctx context.Context, tx pgx.Tx, operation, planned string) error {
	key := "RESOURCE_RECONCILE:" + operation
	var status string
	e := tx.QueryRow(ctx, "SELECT status FROM jobs WHERE key=$1 FOR UPDATE", key).Scan(&status)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if e == nil {
		if status == "READY" || status == "RETRY_WAIT" || status == "LEASED" {
			return nil // a live generation already owns the obligation
		}
		workflow := uuid.NewString()
		if _, e = tx.Exec(ctx, `INSERT INTO workflows(id,kind,workflow_version,aggregate_type,aggregate_id,stage,state,policy_version,stage_started_at)
 VALUES($1,'RESOURCE_RECONCILE',1,'CHECKOUT_OPERATION',$2,'RECONCILE','RUNNING','order-core-1.0',clock_timestamp())`, workflow, operation); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "UPDATE jobs SET workflow_id=$2,status='READY',attempts=0,run_after=clock_timestamp(),lease_owner=NULL,lease_until=NULL,lease_epoch=lease_epoch+1,error_code=NULL WHERE key=$1", key, workflow); e != nil {
			return e
		}
		return r.Store.audit(ctx, tx, "", "", "CHECKOUT_RECONCILE_REARMED", map[string]any{"operation_id": operation})
	}
	workflow, job := uuid.NewString(), uuid.NewString()
	input, _ := json.Marshal(map[string]string{"order_id": planned, "operation_id": operation})
	encrypted, e := r.Store.cipher.Seal("job:"+job, input)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO workflows(id,kind,workflow_version,aggregate_type,aggregate_id,stage,state,policy_version,stage_started_at)
 VALUES($1,'RESOURCE_RECONCILE',1,'CHECKOUT_OPERATION',$2,'RECONCILE','RUNNING','order-core-1.0',clock_timestamp())`, workflow, operation); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO jobs(id,kind,key,stage,status,cohort,workflow_id,input_version,input_cipher,input_hash,lane)
 VALUES($1,'RESOURCE_RECONCILE',$2,'RECONCILE','READY',$3,$4,1,$5,$6,'RECONCILE')`, job, key, Cohort, workflow, encrypted, hash(input))
	return e
}

// parkTx moves a claimed checkout job to PARKED + MANUAL_REVIEW and hands the
// obligation to a RESOURCE_RECONCILE job, all inside the caller's fenced tx.
func (r *CheckoutRuntime) parkTx(ctx context.Context, tx pgx.Tx, w checkoutWork, reason string) error {
	if _, e := tx.Exec(ctx, "UPDATE checkout_operations SET status='MANUAL_REVIEW',error_code=$2,error_http=503 WHERE id=$1", w.Operation, reason); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, "UPDATE workflows SET state='MANUAL_REVIEW',version=version+1 WHERE id=$1", w.Workflow); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, "UPDATE jobs SET status='PARKED',error_code=$2,lease_owner=NULL,lease_until=NULL WHERE id=$1", w.JobID, reason); e != nil {
		return e
	}
	if e := r.ensureReconcileTx(ctx, tx, w.Operation, w.Planned); e != nil {
		return e
	}
	return r.Store.audit(ctx, tx, "", "", "CHECKOUT_PARKED", map[string]any{"operation_id": w.Operation, "stage": w.Stage, "reason": reason})
}

// deadlineGate reports whether this attempt must stop before dispatching a
// mutation because the stage deadline has passed. A clock read error is
// returned to the caller, which must stop the attempt: executing without a
// verified clock could dispatch mutations past the stage cutoff.
func (r *CheckoutRuntime) deadlineGate(ctx context.Context, w checkoutWork) (bool, error) {
	var now time.Time
	if e := r.Store.db.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); e != nil {
		return false, e
	}
	return stageDeadlineExceeded(w.Deadline, now), nil
}

// park is the fenced entry point for parking outside the retry path
// (for example when the stage deadline has passed before execution).
func (r *CheckoutRuntime) park(ctx context.Context, w checkoutWork, reason string) error {
	return r.fenced(ctx, w, func(tx pgx.Tx) error { return r.parkTx(ctx, tx, w, reason) })
}

func (r *CheckoutRuntime) retry(ctx context.Context, w checkoutWork, cause error) error {
	return r.fenced(ctx, w, func(tx pgx.Tx) error {
		if w.Attempts >= 20 {
			return r.parkTx(ctx, tx, w, "CHECKOUT_DEPENDENCY_RETRY")
		}
		status := "WAITING_RETRY"
		if w.Stage == "COMPENSATE" {
			status = "COMPENSATING"
		}
		if _, e := tx.Exec(ctx, "UPDATE checkout_operations SET status=$2,error_code='CHECKOUT_DEPENDENCY_RETRY',error_http=503 WHERE id=$1", w.Operation, status); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, `UPDATE jobs SET status='RETRY_WAIT',run_after=clock_timestamp()+interval '1 second',error_code='CHECKOUT_DEPENDENCY_RETRY',lease_owner=NULL,lease_until=NULL WHERE id=$1`, w.JobID)
		return e
	})
}
func (r *CheckoutRuntime) advance(ctx context.Context, w checkoutWork, stage string, terms core.SnapshotInput, proof *core.ResourceProof) error {
	raw, _ := json.Marshal(terms)
	encrypted, e := r.Store.cipher.Seal("canonical:"+w.Operation, raw)
	if e != nil {
		return e
	}
	return r.fenced(ctx, w, func(tx pgx.Tx) error {
		var reservation any
		var expires any
		if proof != nil {
			reservation = proof.ReservationID
			expires = proof.ExpiresAt
		}
		if _, e := tx.Exec(ctx, `UPDATE checkout_operations SET status='PROCESSING',stage=$2,error_code=NULL,error_http=NULL,canonical_cipher=$3,canonical_hash=$4,reservation_id=COALESCE($5,reservation_id),reservation_expires_at=COALESCE($6,reservation_expires_at) WHERE id=$1`, w.Operation, stage, encrypted, hash(raw), reservation, expires); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, "UPDATE workflows SET stage=$2,stage_started_at=clock_timestamp(),stage_deadline=clock_timestamp()+interval '15 minutes',version=version+1 WHERE id=$1", w.Workflow, stage); e != nil {
			return e
		}
		kind := "CHECKOUT_VALIDATE"
		if stage == "PLACE" {
			kind = "ORDER_PLACE"
		}
		_, e := tx.Exec(ctx, "UPDATE jobs SET kind=$2,stage=$3,status='READY',attempts=0,lease_owner=NULL,lease_until=NULL,run_after=clock_timestamp() WHERE id=$1", w.JobID, kind, stage)
		return e
	})
}
func (r *CheckoutRuntime) fail(ctx context.Context, w checkoutWork, reason string) error {
	return r.fenced(ctx, w, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "UPDATE checkout_operations SET status='FAILED',stage=$3,error_code=$2,error_http=409,completed_at=clock_timestamp() WHERE id=$1", w.Operation, reason, w.Stage); e != nil {
			return e
		}
		outcome := "REJECTED"
		if w.Stage == "COMPENSATE" {
			outcome = "COMPENSATED"
		}
		if _, e := tx.Exec(ctx, "UPDATE workflows SET stage='DONE',state='COMPLETED',completion_outcome=$2,version=version+1 WHERE id=$1", w.Workflow, outcome); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, "UPDATE checkout_submission_guards SET state='RELEASED',version=version+1 WHERE operation_id=$1 AND state='ACTIVE'", w.Operation); e != nil {
			return e
		}
		_, e := tx.Exec(ctx, "UPDATE jobs SET status='DONE',lease_owner=NULL,lease_until=NULL WHERE id=$1", w.JobID)
		if e != nil {
			return e
		}
		return r.Store.audit(ctx, tx, "", "ORDER_CORE", "CHECKOUT_TERMINAL", map[string]any{"operation_id": w.Operation, "reason": reason, "outcome": outcome})
	})
}
func (r *CheckoutRuntime) Work(ctx context.Context) (bool, error) {
	if r.Source == nil || r.Inventory == nil {
		return false, ErrCapability
	}
	w, e := r.claim(ctx)
	if errors.Is(e, pgx.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	// Execution budget (ADR010: 20 attempts per stage) is enforced BEFORE
	// dispatch, not only after a failure: a job that was resumed or whose
	// lease expired with an exhausted budget parks again without touching
	// any remote system or local mutation.
	if w.Attempts > 20 {
		return true, r.park(context.WithoutCancel(ctx), w, "CHECKOUT_DEPENDENCY_RETRY")
	}
	// E_DEADLINE gate, fail-closed: an unreadable DB clock stops the attempt
	// (retry), and a passed stage deadline parks the operation with a
	// reconcile obligation instead of executing against stale terms.
	if stop, e := r.deadlineGate(ctx, w); e != nil {
		_ = r.retry(context.WithoutCancel(ctx), w, e)
		return true, e
	} else if stop {
		return true, r.park(context.WithoutCancel(ctx), w, "STAGE_DEADLINE_EXCEEDED")
	}
	raw, e := r.Store.cipher.Open("accepted:"+w.Operation+":"+w.Scope, w.Input)
	if e != nil {
		return true, e
	}
	var accepted AcceptedCheckout
	if json.Unmarshal(raw, &accepted) != nil {
		return true, ErrIntegrity
	}
	terms := accepted.Terms
	if w.Canonical != nil {
		raw, e = r.Store.cipher.Open("canonical:"+w.Operation, w.Canonical)
		if e != nil {
			return true, e
		}
		if json.Unmarshal(raw, &terms) != nil {
			return true, ErrIntegrity
		}
	}
	switch w.Stage {
	case "VALIDATE":
		e = r.Source.Revalidate(ctx, terms, accepted.ShippingQuoteSelection)
		if e != nil {
			if errors.Is(e, ErrTermsChanged) {
				return true, r.fail(ctx, w, "TERMS_CHANGED")
			}
			break
		}
		var now time.Time
		e = r.Store.db.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now)
		if e != nil {
			break
		}
		// A backward VM/DB clock is transient. Preserve the accepted evidence and
		// retry; it must not be relabelled as invalid customer terms.
		if now.Before(w.Accepted) {
			e = core.ErrDeadline
			break
		}
		if !now.Before(accepted.QuoteExpires) || !now.Add(30*time.Second).Before(terms.Shipping.ValidUntil) {
			return true, r.fail(ctx, w, "CHECKOUT_TERMS_EXPIRED")
		}
		terms.OrderID = w.Planned
		terms.OperationID = w.Operation
		terms.SnapshotID = uuid.NewString()
		terms.PlacedAt = now
		terms.Provenance.AcceptedAt = w.Accepted
		terms.Provenance.CanonicalizedAt = now
		if terms.Payment.Method == "VIETQR" {
			expiry := now.Add(15 * time.Minute)
			if terms.Shipping.ValidUntil.Before(expiry) {
				expiry = terms.Shipping.ValidUntil
			}
			if terms.Voucher != nil && terms.Voucher.ValidUntil.Before(expiry) {
				expiry = terms.Voucher.ValidUntil
			}
			terms.Payment.ExpiresAt = &expiry
		}
		if _, e = core.NewSnapshot(terms); e != nil {
			return true, r.fail(ctx, w, "INVALID_CANONICAL_TERMS")
		}
		if stop, e := r.deadlineGate(ctx, w); e != nil {
			_ = r.retry(context.WithoutCancel(ctx), w, e)
			return true, e
		} else if stop {
			return true, r.park(context.WithoutCancel(ctx), w, "STAGE_DEADLINE_EXCEEDED")
		}
		return true, r.advance(ctx, w, "RESERVE", terms, nil)
	case "RESERVE":
		var now time.Time
		if e = r.Store.db.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); e != nil {
			break
		}
		if !now.Add(30*time.Second).Before(terms.Shipping.ValidUntil) || (terms.Payment.ExpiresAt != nil && !now.Add(30*time.Second).Before(*terms.Payment.ExpiresAt)) {
			return true, r.advance(ctx, w, "COMPENSATE", terms, nil)
		}
		if stop, e := r.deadlineGate(ctx, w); e != nil {
			_ = r.retry(context.WithoutCancel(ctx), w, e)
			return true, e
		} else if stop {
			return true, r.park(context.WithoutCancel(ctx), w, "STAGE_DEADLINE_EXCEEDED")
		}
		var proof core.ResourceProof
		proof, e = r.Inventory.Reserve(ctx, terms, "inventory:reserve:"+w.Planned)
		if errors.Is(e, core.ErrInsufficientStock) {
			return true, r.fail(ctx, w, "INSUFFICIENT_STOCK")
		}
		if e != nil {
			break
		}
		if proof.State != "RESERVED" {
			return true, r.advance(ctx, w, "COMPENSATE", terms, &proof)
		}
		if terms.Voucher != nil {
			if r.Promotion == nil {
				e = ErrCapability
				break
			}
			var held *core.VoucherTerms
			held, e = r.Promotion.Hold(ctx, terms)
			if errors.Is(e, core.ErrVoucherRejected) {
				return true, r.advance(ctx, w, "COMPENSATE", terms, &proof)
			}
			if e != nil {
				break
			}
			terms.Voucher = held
			if terms.Payment.ExpiresAt != nil && terms.Voucher.HoldExpiresAt.Before(*terms.Payment.ExpiresAt) {
				terms.Payment.ExpiresAt = terms.Voucher.HoldExpiresAt
			}
		}
		if terms.Payment.ExpiresAt != nil && proof.ExpiresAt.Before(*terms.Payment.ExpiresAt) {
			terms.Payment.ExpiresAt = &proof.ExpiresAt
		}
		stage := "PLACE"
		if terms.Payment.Method == "COD" {
			stage = "COD_FINALIZE"
		}
		return true, r.advance(ctx, w, stage, terms, &proof)
	case "PLACE", "COD_FINALIZE", "COMPENSATE":
		if stop, e := r.deadlineGate(ctx, w); e != nil {
			_ = r.retry(context.WithoutCancel(ctx), w, e)
			return true, e
		} else if stop {
			return true, r.park(context.WithoutCancel(ctx), w, "STAGE_DEADLINE_EXCEEDED")
		}
		// Re-query the original reserve key after every retry: the remote proof,
		// never a reconstructed local reservation, is the placement authority.
		proof, err := r.Inventory.Lookup(ctx, terms, "inventory:reserve:"+w.Planned)
		if err != nil {
			e = err
			break
		}
		// The Lookup is a verification query; the deadline may have passed
		// while it ran. Re-check before any mutation (Release/Commit/Place).
		if stop, e := r.deadlineGate(ctx, w); e != nil {
			_ = r.retry(context.WithoutCancel(ctx), w, e)
			return true, e
		} else if stop {
			return true, r.park(context.WithoutCancel(ctx), w, "STAGE_DEADLINE_EXCEEDED")
		}
		if w.Stage == "COMPENSATE" {
			if terms.Voucher != nil {
				if r.Promotion == nil {
					e = ErrCapability
					break
				}
				if e = r.Promotion.Release(ctx, terms); e != nil {
					break
				}
			}
			proof, e = r.Inventory.Release(ctx, terms, proof, "inventory:release:"+w.Planned)
			if e != nil {
				break
			}
			if proof.State != "RELEASED" && proof.State != "EXPIRED" {
				e = ErrIntegrity
				break
			}
			return true, r.fail(ctx, w, "CHECKOUT_COMPENSATED")
		}
		if w.Stage == "COD_FINALIZE" {
			proof, e = r.Inventory.Commit(ctx, terms, proof, "inventory:cod-finalize:"+w.Planned)
			if e != nil {
				break
			}
			if proof.State != "COMMITTED" {
				return true, r.advance(ctx, w, "COMPENSATE", terms, &proof)
			}
			return true, r.advance(ctx, w, "PLACE", terms, &proof)
		}
		if terms.Payment.Method == "COD" {
			proof, e = r.Inventory.Commit(ctx, terms, proof, "inventory:cod-finalize:"+w.Planned)
			if e != nil {
				break
			}
		}
		if terms.Voucher != nil {
			if r.Promotion == nil {
				e = ErrCapability
				break
			}
			if _, e = r.Promotion.Hold(ctx, terms); e != nil {
				if errors.Is(e, core.ErrVoucherRejected) {
					return true, r.advance(ctx, w, "COMPENSATE", terms, &proof)
				}
				break
			}
		}
		// Final cutoff immediately before the placement transaction.
		if stop, e := r.deadlineGate(ctx, w); e != nil {
			_ = r.retry(context.WithoutCancel(ctx), w, e)
			return true, e
		} else if stop {
			return true, r.park(context.WithoutCancel(ctx), w, "STAGE_DEADLINE_EXCEEDED")
		}
		_, e = r.Store.Place(ctx, Placement{w.Operation, w.LeaseFence, proof})
		if errors.Is(e, core.ErrDeadline) || errors.Is(e, core.ErrSnapshot) || errors.Is(e, core.ErrProof) {
			return true, r.advance(ctx, w, "COMPENSATE", terms, &proof)
		}
		if e == nil {
			return true, nil
		}
	default:
		e = ErrIntegrity
	}
	_ = r.retry(context.WithoutCancel(ctx), w, e)
	return true, e
}
func (r *CheckoutRuntime) Recover(ctx context.Context, id, actor, warehouse, merchant, key, reason string) error {
	return r.RecoverAuthorized(ctx, id, actor, domain.PermissionScope{Global: warehouse == "", IDs: []string{warehouse}}, merchant, key, reason)
}

func (r *CheckoutRuntime) RecoverAuthorized(ctx context.Context, id, actor string, scopeGrant domain.PermissionScope, merchant, key, reason string) error {
	if !validID(id) || !commandKey(key) || reason == "" || len(reason) > 1000 {
		return ErrInput
	}
	body, _ := json.Marshal([]string{id, reason})
	requestHash := hash(body)
	return r.Store.runner.Do(ctx, func(tx pgx.Tx) error {
		var state, scope string
		var raw []byte
		if e := tx.QueryRow(ctx, "SELECT status,scope,input_cipher FROM checkout_operations WHERE id=$1 AND cohort=$2 FOR UPDATE", id, Cohort).Scan(&state, &scope, &raw); e != nil {
			return e
		}
		clear, e := r.Store.cipher.Open("accepted:"+id+":"+scope, raw)
		if e != nil {
			return e
		}
		var accepted AcceptedCheckout
		if json.Unmarshal(clear, &accepted) != nil {
			return ErrIntegrity
		}
		if accepted.Terms.MerchantID != merchant || !scopeGrant.Allows(accepted.Terms.WarehouseID) {
			return ErrForbidden
		}
		var prior string
		e = tx.QueryRow(ctx, "SELECT request_hash FROM command_registry WHERE scope=$1 AND kind=$2 AND key=$3", actor, "CHECKOUT_RECOVER:"+id, key).Scan(&prior)
		if e == nil {
			if prior != requestHash {
				return ErrConflict
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if state != "MANUAL_REVIEW" {
			return ErrConflict
		}
		tag, e := tx.Exec(ctx, "UPDATE jobs SET status='READY',attempts=0,run_after=clock_timestamp(),lease_owner=NULL,lease_until=NULL,lease_epoch=lease_epoch+1 WHERE cohort=$1 AND status='PARKED' AND workflow_id IN(SELECT id FROM workflows WHERE kind='CHECKOUT' AND aggregate_id=$2)", Cohort, id)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		if _, e = tx.Exec(ctx, "UPDATE workflows SET state='RUNNING',stage_started_at=clock_timestamp(),stage_deadline=clock_timestamp()+interval '15 minutes',version=version+1 WHERE kind='CHECKOUT' AND aggregate_id=$1", id); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "UPDATE checkout_operations SET status='WAITING_RETRY' WHERE id=$1", id); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "INSERT INTO command_registry(scope,kind,key,request_hash,response) VALUES($1,$2,$3,$4,'{}')", actor, "CHECKOUT_RECOVER:"+id, key, requestHash); e != nil {
			return e
		}
		return r.Store.audit(ctx, tx, "", actor, "CHECKOUT_RECOVER", map[string]any{"operation_id": id, "reason": reason})
	})
}

func (s *Store) ReadAcceptance(ctx context.Context, id, scope string) (Acceptance, error) {
	var a Acceptance
	e := s.db.QueryRow(ctx, `SELECT c.id,c.planned_order_id,o.id,c.status,c.accepted_at FROM checkout_operations c LEFT JOIN orders o ON o.operation_id=c.id WHERE c.id=$1 AND c.scope=$2 AND c.cohort=$3`, id, scope, Cohort).Scan(&a.OperationID, &a.PlannedOrderID, &a.OrderID, &a.Status, &a.AcceptedAt)
	return a, e
}
