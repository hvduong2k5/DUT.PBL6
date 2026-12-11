package postgres

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/stretchr/testify/require"
)

type intakeReadTrace struct{ statements []string }

func (t *intakeReadTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	t.statements = append(t.statements, strings.TrimSpace(strings.ToLower(data.SQL)))
	return ctx
}
func (*intakeReadTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestInspectReturnIntakeReadOnlyAndRedacted(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo := NewReturnRepository(pool)
	empty, err := repo.InspectReturnIntake(ctx, IntakeStatusQuery{Limit: 10})
	require.NoError(t, err)
	require.Empty(t, empty.Items)
	require.False(t, empty.HasMore)
	require.NotNil(t, empty.Items)
	fixture, input := returnFixture()
	input.CustomerNote = "private-note-do-not-report"
	fixture.value.PickupAddress.Street = "private-street-do-not-report"
	privateCustomer := input.ActorID.String()
	pending := &faultCreateRepository{ReturnRepository: repo, fault: "before"}
	_, _, err = careReturns.NewService(pending, fixture, nil).WithAdmission(synchronizedAdmission{}).Create(ctx, input)
	require.Error(t, err)
	var readyID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT case_id FROM return_create_intents WHERE customer_id=$1`, input.ActorID).Scan(&readyID))
	expiredFixture, expiredInput := returnFixture()
	expiredInput.EvidenceFileIDs = []uuid.UUID{seedReturnEvidence(t, ctx, pool, expiredInput.ActorID)}
	pending.fault = "before"
	_, _, err = careReturns.NewService(pending, expiredFixture, nil).WithAdmission(synchronizedAdmission{}).Create(ctx, expiredInput)
	require.Error(t, err)
	_, err = pool.Exec(ctx, `UPDATE media_files SET expires_at=NOW()-interval '1 second' WHERE id=$1`, expiredInput.EvidenceFileIDs[0])
	require.NoError(t, err)
	committedFixture, committedInput := returnFixture()
	committed, _, err := careReturns.NewService(repo, committedFixture, nil).WithAdmission(synchronizedAdmission{}).Create(ctx, committedInput)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE outbox_events SET attempts=2,last_error='private-provider-error-do-not-report' WHERE aggregate_id=$1`, committed.ID)
	require.NoError(t, err)

	// The inspector must succeed with session-level writes prohibited as well.
	cfg := pool.Config().Copy()
	tracer := &intakeReadTrace{}
	cfg.ConnConfig.Tracer = tracer
	cfg.MaxConns = 1
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	reader, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	defer reader.Close()
	report, err := NewReturnRepository(reader).InspectReturnIntake(ctx, IntakeStatusQuery{Limit: 100})
	require.NoError(t, err)
	require.Len(t, report.Items, 3)
	require.Equal(t, "NOT_QUERIED", report.OrderAdmissionState)
	require.False(t, report.ObservedAt.IsZero())
	byID := map[uuid.UUID]IntakeStatus{}
	for _, item := range report.Items {
		byID[item.CaseID] = item
	}
	require.Equal(t, "CASE_MISSING", byID[readyID].LocalState)
	require.Equal(t, "RETRY_IDENTICAL_REQUEST_ONLY", byID[readyID].ReviewHint)
	require.Equal(t, "OUTBOX_REVIEW_REQUIRED", byID[committed.ID].ReviewHint)
	require.True(t, byID[committed.ID].LatestProofPresent)
	require.Equal(t, 1, byID[committed.ID].UnpublishedHoldEvents)
	require.Equal(t, 1, byID[committed.ID].RetriedHoldEvents)
	var unavailable int
	for _, item := range report.Items {
		unavailable += item.PendingEvidenceNotReady
		if item.PendingEvidenceNotReady > 0 {
			require.Equal(t, "EVIDENCE_REVIEW_REQUIRED", item.ReviewHint)
		}
	}
	require.Equal(t, 1, unavailable)
	encoded, err := json.Marshal(report)
	require.NoError(t, err)
	for _, private := range []string{privateCustomer, input.IdempotencyKey, input.CustomerNote, fixture.value.PickupAddress.Street, expiredInput.EvidenceFileIDs[0].String(), "private-provider-error-do-not-report", "key_hash", "request_hash", "payload"} {
		require.NotContains(t, string(encoded), private)
	}
	require.Contains(t, tracer.statements, "begin isolation level repeatable read read only")
	for _, sql := range tracer.statements {
		require.True(t, strings.HasPrefix(sql, "select ") || strings.HasPrefix(sql, "begin ") || strings.HasPrefix(sql, "set local ") || sql == "commit" || sql == "rollback", "unexpected SQL: %s", sql)
	}
	assertRowCount(t, ctx, pool, "return_create_intents", 3)
	assertRowCount(t, ctx, pool, "return_cases", 1)
	assertRowCount(t, ctx, pool, "outbox_events", 1)

	// Cursor pages do not duplicate or skip local intents in a stable dataset.
	var cursor uuid.UUID
	seen := map[uuid.UUID]bool{}
	for range 3 {
		page, err := repo.InspectReturnIntake(ctx, IntakeStatusQuery{Limit: 1, AfterCaseID: cursor})
		require.NoError(t, err)
		require.Len(t, page.Items, 1)
		id := page.Items[0].CaseID
		require.False(t, seen[id])
		seen[id] = true
		if page.HasMore {
			require.NotNil(t, page.NextAfterCaseID)
			cursor = *page.NextAfterCaseID
		} else {
			require.Len(t, seen, 3)
			require.Nil(t, page.NextAfterCaseID)
		}
	}
	single, err := repo.InspectReturnIntake(ctx, IntakeStatusQuery{Limit: 1, CaseID: committed.ID})
	require.NoError(t, err)
	require.Len(t, single.Items, 1)
	require.False(t, single.HasMore)
	_, err = pool.Exec(ctx, `UPDATE outbox_events SET published_at=NOW() WHERE aggregate_id=$1`, committed.ID)
	require.NoError(t, err)
	single, err = repo.InspectReturnIntake(ctx, IntakeStatusQuery{Limit: 1, CaseID: committed.ID})
	require.NoError(t, err)
	require.Equal(t, "VERIFY_ORDER_PROJECTION", single.Items[0].ReviewHint)
	require.Equal(t, "NOT_QUERIED", single.OrderAdmissionState)

	// Execute the actual operator CLI against this disposable schema, never live.
	command := exec.CommandContext(ctx, "go", "run", "./cmd/return-intake-status", "--case-id", readyID.String())
	command.Dir = "../../.."
	dsn := pool.Config().ConnString()
	schema := pool.Config().ConnConfig.RuntimeParams["search_path"]
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		target, err := url.Parse(dsn)
		require.NoError(t, err)
		query := target.Query()
		query.Set("search_path", schema)
		target.RawQuery = query.Encode()
		dsn = target.String()
	} else {
		dsn += " search_path=" + schema
	}
	command.Env = append(os.Environ(), "DATABASE_URL="+dsn)
	output, err := command.CombinedOutput()
	require.NoError(t, err, "operator CLI failed: %s", output)
	var actual IntakeStatusReport
	require.NoError(t, json.Unmarshal(output, &actual))
	require.Len(t, actual.Items, 1)
	require.Equal(t, readyID, actual.Items[0].CaseID)
	require.NotContains(t, string(output), input.CustomerNote)
}

func TestInspectReturnIntakeRejectsInvalidQuery(t *testing.T) {
	repo := NewReturnRepository(nil)
	for _, query := range []IntakeStatusQuery{{Limit: 0}, {Limit: 101}, {Limit: 1, CaseID: uuid.New(), AfterCaseID: uuid.New()}} {
		_, err := repo.InspectReturnIntake(context.Background(), query)
		require.ErrorIs(t, err, domain.ErrInvalidArgument)
	}
}

func TestInspectReturnIntakeMissingProofNeedsReview(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo := NewReturnRepository(pool)
	fixture, input := returnFixture()
	created, _, err := careReturns.NewService(repo, fixture, nil).WithAdmission(synchronizedAdmission{}).Create(ctx, input)
	require.NoError(t, err)
	// Synthetic corruption in the isolated schema, not a supported repair action.
	_, err = pool.Exec(ctx, `ALTER TABLE return_hold_revisions DISABLE TRIGGER return_hold_revision_immutable; DELETE FROM return_hold_revisions; ALTER TABLE return_hold_revisions ENABLE TRIGGER return_hold_revision_immutable`)
	require.NoError(t, err)
	report, err := repo.InspectReturnIntake(ctx, IntakeStatusQuery{CaseID: created.ID, Limit: 1})
	require.NoError(t, err)
	require.Equal(t, "PROOF_INTEGRITY_REVIEW_REQUIRED", report.Items[0].ReviewHint)
	require.False(t, report.Items[0].LatestProofPresent)
}
