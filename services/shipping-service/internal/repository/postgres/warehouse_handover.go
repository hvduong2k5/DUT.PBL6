package postgres

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/omamx/shipping-service/internal/domain"
	"time"
)

func (r *Repository) HandoverInternalDelivery(ctx context.Context, c domain.WarehouseHandover) (*domain.InternalDeliveryProgressReceipt, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// Assignment, acceptance and driver progress use this same row lock.
	s, err := scanShipment(tx.QueryRow(ctx, selectShipment+` WHERE id=$1 FOR UPDATE`, c.ShipmentID))
	if err != nil {
		return nil, err
	}
	receipt := domain.InternalDeliveryProgressReceipt{ShipmentID: s.ID, ActorID: c.ActorID, AssignmentVersion: c.AssignmentVersion, Status: domain.StatusHandedOver}
	var hash string
	err = tx.QueryRow(ctx, `SELECT revision,event_id,occurred_at,request_hash FROM internal_delivery_handovers
 WHERE actor_id=$1 AND idempotency_key=$2`, c.ActorID, c.IdempotencyKey).Scan(&receipt.Revision, &receipt.EventID, &receipt.OccurredAt, &hash)
	if err == nil {
		if hash != c.RequestHash() {
			return nil, domain.ErrIdempotencyConflict
		}
		return &receipt, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if s.Revision != c.ExpectedRevision {
		return nil, domain.ErrConcurrentUpdate
	}
	if err = domain.ValidateInternalAssignmentState(s.CarrierCode, s.Status, s.CODAmountVND); err != nil {
		return nil, err
	}
	var driver uuid.UUID
	err = tx.QueryRow(ctx, `SELECT d.driver_id FROM internal_deliveries d JOIN internal_delivery_acceptances a
 ON a.shipment_id=d.shipment_id AND a.assignment_version=d.version AND a.driver_id=d.driver_id
 WHERE d.shipment_id=$1 AND d.version=$2`, s.ID, c.AssignmentVersion).Scan(&driver)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrConcurrentUpdate
	}
	if err != nil {
		return nil, err
	}
	if driver == c.ActorID {
		return nil, domain.ErrSelfHandover
	}
	if s.SealCode != c.SealCode {
		return nil, domain.ErrInvalidShipment
	}
	var now time.Time
	if err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		return nil, err
	}
	if err = s.Transition(domain.StatusHandedOver, now); err != nil {
		return nil, err
	}
	s.LastEventAt = &now
	event := domain.NewDomainEvent("handed-over", s, now)
	tracking := domain.TrackingEvent{ID: uuid.New(), ShipmentID: s.ID, ExternalEventID: event.ID.String(), CarrierCode: s.CarrierCode, ProviderStatusCode: string(s.Status), MappedStatus: s.Status, MappingResult: "APPLIED", PublicDescription: "Kho đã bàn giao cho tài xế", EventAt: now, ReceivedAt: now}
	if err = saveShipmentTx(ctx, tx, s, c.ExpectedRevision, &tracking, &event); err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO internal_delivery_handovers(shipment_id,assignment_version,revision,actor_id,event_id,occurred_at,idempotency_key,request_hash)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, s.ID, c.AssignmentVersion, s.Revision, c.ActorID, event.ID, now, c.IdempotencyKey, c.RequestHash())
	if isUniqueViolation(err) {
		return nil, domain.ErrIdempotencyConflict
	}
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	receipt.EventID = event.ID
	receipt.OccurredAt = now
	receipt.Revision = s.Revision
	return &receipt, nil
}
