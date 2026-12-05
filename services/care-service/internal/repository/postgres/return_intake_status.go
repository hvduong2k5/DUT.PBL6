package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
)

// IntakeStatus contains operational identifiers/counts only. In particular it
// never contains the private intent payload, customer identity, keys or errors.
type IntakeStatus struct {
	CaseID                  uuid.UUID `json:"case_id"`
	OrderID                 string    `json:"order_id"`
	CreatedAt               time.Time `json:"intent_created_at"`
	LocalState              string    `json:"local_state"`
	CaseStatus              string    `json:"case_status,omitempty"`
	CaseRevision            int       `json:"case_revision,omitempty"`
	PendingEvidenceNotReady int       `json:"pending_evidence_not_ready"`
	LatestProofPresent      bool      `json:"latest_proof_present"`
	UnpublishedHoldEvents   int       `json:"unpublished_hold_events"`
	RetriedHoldEvents       int       `json:"retried_hold_events"`
	ReviewHint              string    `json:"review_hint"`
}

type IntakeStatusQuery struct {
	CaseID      uuid.UUID
	AfterCaseID uuid.UUID
	Limit       int
}

type IntakeStatusReport struct {
	ContractVersion     string         `json:"contract_version"`
	ObservedAt          time.Time      `json:"observed_at"`
	OrderAdmissionState string         `json:"order_admission_state"`
	Items               []IntakeStatus `json:"items"`
	HasMore             bool           `json:"has_more"`
	NextAfterCaseID     *uuid.UUID     `json:"next_after_case_id,omitempty"`
}

// InspectReturnIntake is intentionally read-only and local to Care. Published
// outbox rows are NOT evidence that Order has confirmed or released its barrier.
func (r *ReturnRepository) InspectReturnIntake(ctx context.Context, query IntakeStatusQuery) (IntakeStatusReport, error) {
	if query.Limit < 1 || query.Limit > 100 || (query.CaseID != uuid.Nil && query.AfterCaseID != uuid.Nil) {
		return IntakeStatusReport{}, domain.ErrInvalidArgument
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return IntakeStatusReport{}, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err = tx.Exec(ctx, `SET LOCAL statement_timeout='5s'`); err != nil {
		return IntakeStatusReport{}, err
	}
	report := IntakeStatusReport{ContractVersion: "care-return-intake-status.v1", OrderAdmissionState: "NOT_QUERIED", Items: []IntakeStatus{}}
	if err = tx.QueryRow(ctx, `SELECT transaction_timestamp()`).Scan(&report.ObservedAt); err != nil {
		return IntakeStatusReport{}, err
	}
	rows, err := tx.Query(ctx, `
 SELECT i.case_id,COALESCE(i.payload #>> '{Case,order_id}',''),i.created_at,
        c.id IS NOT NULL,x.case_id IS NOT NULL,COALESCE(c.status,''),COALESCE(c.version,0),
        CASE WHEN c.id IS NOT NULL THEN 0 ELSE (
          SELECT count(*) FROM jsonb_array_elements_text(COALESCE(i.payload #> '{Case,evidence_file_ids}','[]'::jsonb)) e(id)
          WHERE NOT EXISTS(SELECT 1 FROM media_files m WHERE m.id::text=e.id
            AND m.owner_id=i.customer_id AND m.purpose='RETURN_EVIDENCE'
            AND m.status='READY' AND m.scan_status='CLEAN' AND m.expires_at>transaction_timestamp())
        ) END,
        EXISTS(SELECT 1 FROM return_hold_revisions h WHERE h.case_id=c.id AND h.revision=c.version),
        (SELECT count(*) FROM outbox_events o WHERE o.aggregate_id=i.case_id::text
          AND o.aggregate_type='RETURN_CASE' AND o.event_type=$4 AND o.published_at IS NULL),
        (SELECT count(*) FROM outbox_events o WHERE o.aggregate_id=i.case_id::text
          AND o.aggregate_type='RETURN_CASE' AND o.event_type=$4 AND o.published_at IS NULL AND o.attempts>0)
 FROM return_create_intents i LEFT JOIN return_cases c ON c.id=i.case_id
 LEFT JOIN return_intake_cancellations x ON x.case_id=i.case_id
 WHERE ($1::uuid='00000000-0000-0000-0000-000000000000' OR i.case_id=$1)
   AND ($2::uuid='00000000-0000-0000-0000-000000000000' OR i.case_id>$2)
 ORDER BY i.case_id LIMIT $3`, query.CaseID, query.AfterCaseID, query.Limit+1, ReturnHoldEventType)
	if err != nil {
		return IntakeStatusReport{}, err
	}
	for rows.Next() {
		var item IntakeStatus
		var committed bool
		var cancelled bool
		if err = rows.Scan(&item.CaseID, &item.OrderID, &item.CreatedAt, &committed, &cancelled, &item.CaseStatus, &item.CaseRevision, &item.PendingEvidenceNotReady, &item.LatestProofPresent, &item.UnpublishedHoldEvents, &item.RetriedHoldEvents); err != nil {
			rows.Close()
			return IntakeStatusReport{}, err
		}
		// Do not let malformed private JSON be reflected as an arbitrary output string.
		id, parseErr := uuid.Parse(item.OrderID)
		if parseErr != nil || id == uuid.Nil || id.String() != item.OrderID {
			rows.Close()
			return IntakeStatusReport{}, domain.ErrConflict
		}
		if cancelled {
			item.LocalState = "CANCELLED_LOCAL"
			item.ReviewHint = "VERIFY_ORDER_ADMISSION_NO_RELEASE_PROOF"
		} else if !committed {
			item.LocalState = "CASE_MISSING"
			item.ReviewHint = "RETRY_IDENTICAL_REQUEST_ONLY"
			if item.PendingEvidenceNotReady > 0 {
				item.ReviewHint = "EVIDENCE_REVIEW_REQUIRED"
			}
		} else {
			item.LocalState = "CASE_COMMITTED"
			item.ReviewHint = "VERIFY_ORDER_PROJECTION"
			if !item.LatestProofPresent {
				item.ReviewHint = "PROOF_INTEGRITY_REVIEW_REQUIRED"
			} else if item.UnpublishedHoldEvents > 0 {
				item.ReviewHint = "OUTBOX_REVIEW_REQUIRED"
			}
		}
		report.Items = append(report.Items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return IntakeStatusReport{}, err
	}
	if len(report.Items) > query.Limit {
		report.HasMore = true
		report.Items = report.Items[:query.Limit]
		last := report.Items[len(report.Items)-1].CaseID
		report.NextAfterCaseID = &last
	}
	if err = tx.Commit(ctx); err != nil {
		return IntakeStatusReport{}, err
	}
	return report, nil
}
