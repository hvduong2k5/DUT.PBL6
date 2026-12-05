package worker

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/repository/postgres"
	"github.com/omamx/care-service/internal/shipping"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var pickupRecoveryTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "care_return_pickup_recovery_total", Help: "Durable reverse pickup recovery attempts; no case IDs or provider errors in labels.",
}, []string{"outcome"})

type ReversePickupRecoverer interface {
	RecoverReversePickup(context.Context, uuid.UUID, uuid.UUID) error
}

func RunReturnPickups(ctx context.Context, repo *postgres.ReturnRepository, service ReversePickupRecoverer) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		ProcessReturnPickups(ctx, repo, service)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func ProcessReturnPickups(ctx context.Context, repo *postgres.ReturnRepository, service ReversePickupRecoverer) {
	if service == nil || ctx.Err() != nil {
		return
	}
	claim, cancel := context.WithTimeout(ctx, 5*time.Second)
	items, err := repo.ClaimReturnPickups(claim)
	cancel()
	if err != nil {
		pickupRecoveryTotal.WithLabelValues("claim_error").Inc()
		return
	}
	for _, item := range items {
		call, done := context.WithTimeout(ctx, 10*time.Second)
		err := service.RecoverReversePickup(call, item.CaseID, item.DecisionID)
		done()
		if err == nil {
			pickupRecoveryTotal.WithLabelValues("confirmed").Inc()
			continue
		}
		if ctx.Err() != nil {
			return
		} // Retain the lease for restart; no unbounded shutdown.
		var upstream *shipping.Error
		conflict := errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrNotFound)
		if errors.As(err, &upstream) {
			// Authentication/configuration, invalid commands and business conflicts need
			// review. Only timeout/throttle/server failures are automatically retried.
			conflict = upstream.StatusCode >= 400 && upstream.StatusCode < 500 && upstream.StatusCode != 408 && upstream.StatusCode != 429
		}
		finish, done := context.WithTimeout(ctx, 5*time.Second)
		persistErr := repo.FailReturnPickup(finish, item, conflict)
		done()
		outcome := "retry_scheduled"
		if conflict || item.Attempts >= 8 {
			outcome = "review_required"
		}
		if persistErr != nil {
			outcome = "persist_conflict_or_error"
		}
		pickupRecoveryTotal.WithLabelValues(outcome).Inc()
	}
}
