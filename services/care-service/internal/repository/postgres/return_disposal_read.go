package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/inspection"
)

// DisposalProgress lists what Inventory attested for the case. An unknown case is
// not found; a known case without completions is an empty list, not an error.
func (r *ReturnRepository) DisposalProgress(ctx context.Context, caseID uuid.UUID) (domain.ReturnDisposalProgress, error) {
	out := domain.ReturnDisposalProgress{CaseID: caseID, Completions: []domain.ReturnDisposalCompletion{}}
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM return_cases WHERE id=$1)`, caseID).Scan(&exists); err != nil {
		return out, err
	}
	if !exists {
		return out, domain.ErrNotFound
	}
	rows, err := r.pool.Query(ctx, `SELECT proposal_id,inspection_id,revision,payload,occurred_at,projected_at FROM return_disposal_observations WHERE case_id=$1 ORDER BY occurred_at,proposal_id`, caseID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var c domain.ReturnDisposalCompletion
		var raw []byte
		if err := rows.Scan(&c.ProposalID, &c.InspectionID, &c.Revision, &raw, &c.OccurredAt, &c.ObservedAt); err != nil {
			return out, err
		}
		var event inspection.DisposalEvent
		if json.Unmarshal(raw, &event) != nil {
			return out, errors.New("invalid retained disposal observation")
		}
		c.Lines = make([]domain.ReturnDisposalLine, 0, len(event.Data.Lines))
		for _, l := range event.Data.Lines {
			id, err := uuid.Parse(l.CaseLineID)
			if err != nil {
				return out, errors.New("invalid retained disposal line")
			}
			c.Lines = append(c.Lines, domain.ReturnDisposalLine{CaseLineID: id, Quantity: l.Quantity})
		}
		out.Completions = append(out.Completions, c)
	}
	if err := rows.Err(); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	return out, nil
}
