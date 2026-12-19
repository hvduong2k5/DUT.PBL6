package postgres

import (
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestIntakeReleaseFinalAttemptCrashRequiresReview(t *testing.T) {
	ctx, pool := returnTestPool(t)
	repo, record, _ := pendingIntake(t, ctx, pool)
	_, err := repo.RequestIntakeRelease(ctx, record.Case.ID, uuid.New(), "Evidence expired", uuid.NewString())
	require.NoError(t, err)
	leases, err := repo.ClaimIntakeReleases(ctx)
	require.NoError(t, err)
	require.Len(t, leases, 1)
	// Synthetic final-attempt crash; the expired lease must not strand a job.
	_, err = pool.Exec(ctx, `UPDATE return_intake_release_jobs SET attempts=8,lease_until=clock_timestamp()-interval '1 second',version=version+1`)
	require.NoError(t, err)
	leases, err = repo.ClaimIntakeReleases(ctx)
	require.NoError(t, err)
	require.Empty(t, leases)
	s, err := repo.IntakeReleaseStatus(ctx, record.Case.ID)
	require.NoError(t, err)
	require.Equal(t, "REVIEW_REQUIRED", s.Status)
	require.Equal(t, "RETRY_EXHAUSTED", *s.FailureCode)
}
