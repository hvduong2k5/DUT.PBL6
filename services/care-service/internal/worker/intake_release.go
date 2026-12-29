package worker

import (
	"context"
	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/repository/postgres"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"time"
)

var intakeReleaseTotal = promauto.NewCounterVec(prometheus.CounterOpts{Name: "care_return_intake_release_total", Help: "Intake release attempts and persistence failures."}, []string{"outcome"})

type IntakeReleaser interface {
	ReleaseCancelledIntake(context.Context, string, uuid.UUID) string
}

// Lease/retry state is durable in SQL. Remote effects run outside transactions;
// lost acknowledgements replay the immutable Order cancellation identity.
func RunIntakeReleases(ctx context.Context, repo *postgres.ReturnRepository, client IntakeReleaser) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		ProcessIntakeReleases(ctx, repo, client)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func ProcessIntakeReleases(ctx context.Context, repo *postgres.ReturnRepository, client IntakeReleaser) {
	if client == nil {
		return
	}
	batch, cancel := context.WithTimeout(ctx, 5*time.Second)
	items, err := repo.ClaimIntakeReleases(batch)
	cancel()
	if err != nil {
		intakeReleaseTotal.WithLabelValues("claim_error").Inc()
		return
	}
	for _, item := range items {
		if ctx.Err() != nil {
			return
		}
		call, done := context.WithTimeout(ctx, 4*time.Second)
		outcome := client.ReleaseCancelledIntake(call, item.OrderID, item.CaseID)
		done()
		finish, done := context.WithTimeout(ctx, 5*time.Second)
		if err := repo.FinishIntakeRelease(finish, item, outcome); err != nil {
			intakeReleaseTotal.WithLabelValues("persist_error").Inc()
		} else {
			intakeReleaseTotal.WithLabelValues(outcome).Inc()
		}
		done()
	}
}
