package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/omamx/shipping-service/internal/application"
	"github.com/omamx/shipping-service/internal/audit"
	"github.com/omamx/shipping-service/internal/domain"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) Ping(ctx context.Context) error { return r.pool.Ping(ctx) }

func (r *Repository) GetQuoteByIdempotencyKey(ctx context.Context, key string) (*domain.ShippingQuote, error) {
	return scanQuote(r.pool.QueryRow(ctx, selectQuote+` WHERE idempotency_key=$1`, key))
}

func (r *Repository) SaveQuote(ctx context.Context, quote *domain.ShippingQuote) (*domain.ShippingQuote, bool, error) {
	destination, err := json.Marshal(quote.Destination)
	if err != nil {
		return nil, false, err
	}
	parcel, err := json.Marshal(quote.Parcel)
	if err != nil {
		return nil, false, err
	}
	persisted, err := scanQuote(r.pool.QueryRow(ctx, `
		INSERT INTO shipping_quotes (
			quote_id, idempotency_key, contract_version, request_hash, destination, parcel,
			preferred_carrier, requested_service, origin_warehouse_id, carrier_code,
			service_code, service_name, fee_vnd, estimated_delivery_at, expires_at, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING quote_id, idempotency_key, contract_version, request_hash, destination, parcel,
			preferred_carrier, requested_service, origin_warehouse_id, carrier_code,
			service_code, service_name, fee_vnd, estimated_delivery_at, expires_at, created_at, quote_version`,
		quote.ID, quote.IdempotencyKey, quote.ContractVersion, quote.RequestHash, destination, parcel,
		quote.PreferredCarrier, quote.RequestedService, quote.OriginWarehouseID, quote.CarrierCode,
		quote.ServiceCode, quote.ServiceName, quote.FeeVND, quote.EstimatedDeliveryAt,
		quote.ExpiresAt, quote.CreatedAt))
	if err == nil {
		return persisted, true, nil
	}
	if !errors.Is(err, domain.ErrQuoteNotFound) {
		return nil, false, err
	}
	persisted, err = r.GetQuoteByIdempotencyKey(ctx, quote.IdempotencyKey)
	return persisted, false, err
}

func (r *Repository) BeginCreation(ctx context.Context, idempotencyKey, requestHash string, shipment *domain.Shipment) (*domain.Shipment, bool, error) {
	recipient, err := json.Marshal(shipment.Recipient)
	if err != nil {
		return nil, false, err
	}
	parcel, err := json.Marshal(shipment.Parcel)
	if err != nil {
		return nil, false, err
	}
	commandTag, err := r.pool.Exec(ctx, `
		INSERT INTO shipments (
			id, shipment_number, idempotency_key, request_hash, order_id, package_id, seal_code,
			carrier_code, service_code, status, recipient, parcel, cod_amount_vnd,
			checkout_fee_vnd, quote_id, ready_generation, items_digest,
			order_snapshot_version, packing_task_id, packing_task_version, packed_at,
			event_version, created_at, updated_at, revision
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25)
		ON CONFLICT (idempotency_key) DO NOTHING`,
		shipment.ID, shipment.ShipmentNumber, idempotencyKey, requestHash, shipment.OrderID, shipment.PackageID,
		shipment.SealCode, shipment.CarrierCode, shipment.ServiceCode, shipment.Status, recipient, parcel,
		shipment.CODAmountVND, shipment.CheckoutFeeVND, shipment.QuoteID, shipment.ReadyGeneration,
		shipment.ItemsDigest, shipment.OrderSnapshotVersion, shipment.PackingTaskID,
		shipment.PackingTaskVersion, shipment.PackedAt, shipment.EventVersion,
		shipment.CreatedAt, shipment.UpdatedAt, shipment.Revision)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, false, fmt.Errorf("%w: order/package already has a shipment", domain.ErrInvalidShipment)
		}
		return nil, false, err
	}
	if commandTag.RowsAffected() == 1 {
		return shipment, true, nil
	}
	var existingHash pgtype.Text
	if err := r.pool.QueryRow(ctx, `SELECT request_hash FROM shipments WHERE idempotency_key=$1`, idempotencyKey).Scan(&existingHash); err != nil {
		return nil, false, err
	}
	if !existingHash.Valid || existingHash.String != requestHash {
		return nil, false, domain.ErrIdempotencyConflict
	}
	existing, err := r.getByIdempotencyKey(ctx, idempotencyKey)
	return existing, false, err
}

func (r *Repository) BeginReturnCreation(ctx context.Context, idempotencyKey, requestHash string, shipment *domain.ReturnShipment) (*domain.ReturnShipment, bool, error) {
	pickup, err := json.Marshal(shipment.PickupAddress)
	if err != nil {
		return nil, false, err
	}
	destination, err := json.Marshal(shipment.Destination)
	if err != nil {
		return nil, false, err
	}
	parcel, err := json.Marshal(shipment.Parcel)
	if err != nil {
		return nil, false, err
	}
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO return_shipments (
			id, shipment_number, return_case_id, order_id, package_id, idempotency_key,
			request_hash, carrier_code, service_code, pickup_address, destination, parcel,
			reason_code, shipping_notes, status, cod_amount_vnd, fee_payer,
			provider_estimated_fee_vnd, failure_code, failure_reason, created_at, updated_at, revision
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,0,'SHOP',0,'','',$16,$17,$18)
		ON CONFLICT DO NOTHING`,
		shipment.ID, shipment.ShipmentNumber, shipment.ReturnCaseID, shipment.OrderID, shipment.PackageID,
		idempotencyKey, requestHash, shipment.CarrierCode, shipment.ServiceCode, pickup, destination, parcel,
		shipment.ReasonCode, shipment.ShippingNotes, shipment.Status, shipment.CreatedAt, shipment.UpdatedAt, shipment.Revision)
	if err != nil {
		return nil, false, err
	}
	if tag.RowsAffected() == 1 {
		return shipment, true, nil
	}
	var existingKey, existingHash string
	err = r.pool.QueryRow(ctx, `
		SELECT idempotency_key, request_hash FROM return_shipments
		WHERE idempotency_key=$1 OR (return_case_id=$2 AND package_id=$3)
		ORDER BY CASE WHEN idempotency_key=$1 THEN 0 ELSE 1 END LIMIT 1`,
		idempotencyKey, shipment.ReturnCaseID, shipment.PackageID).Scan(&existingKey, &existingHash)
	if err != nil {
		return nil, false, err
	}
	if existingKey != idempotencyKey || existingHash != requestHash {
		return nil, false, domain.ErrIdempotencyConflict
	}
	existing, err := scanReturnShipment(r.pool.QueryRow(ctx, selectReturnShipment+` WHERE idempotency_key=$1`, idempotencyKey))
	return existing, false, err
}

func (r *Repository) SaveReturnShipment(ctx context.Context, shipment *domain.ReturnShipment, expectedRevision int64, event *domain.ReturnShipmentEvent) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE return_shipments SET carrier_order_id=$2, tracking_code=$3, status=$4,
			provider_estimated_fee_vnd=$5, failure_code=$6, failure_reason=$7,
			updated_at=$8, revision=$9
		WHERE id=$1 AND revision=$10`,
		shipment.ID, shipment.CarrierOrderID, shipment.TrackingCode, shipment.Status,
		shipment.ProviderEstimatedFeeVND, shipment.FailureCode, shipment.FailureReason,
		shipment.UpdatedAt, shipment.Revision, expectedRevision)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrConcurrentUpdate
	}
	if event != nil {
		payload, marshalErr := json.Marshal(event)
		if marshalErr != nil {
			return marshalErr
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO outbox_events (id, aggregate_id, aggregate_type, event_type, topic, partition_key, payload, occurred_at)
			VALUES ($1,$2,'return_shipment',$3,$4,$5,$6,$7)`,
			event.ID, event.AggregateID, event.Type, event.Topic, event.AggregateID.String(), payload, event.OccurredAt)
		if err != nil {
			return err
		}
		if err = audit.Record(ctx, tx, audit.Entry{
			EntityType: "RETURN_SHIPMENT",
			EntityID:   shipment.ID.String(),
			ActorID:    "shipping-service",
			ActorRole:  "SERVICE",
			Action:     "RETURN_SHIPMENT_" + strings.ToUpper(strings.NewReplacer("-", "_", " ", "_").Replace(string(shipment.Status))),
			Outcome:    "SUCCESS",
			RequestID:  event.ID.String(),
			At:         event.OccurredAt,
			Details: map[string]any{
				"return_shipment_id": shipment.ID.String(),
				"return_case_id":     shipment.ReturnCaseID,
				"order_id":           shipment.OrderID,
				"package_id":         shipment.PackageID,
				"carrier_code":       shipment.CarrierCode,
				"status":             string(shipment.Status),
				"revision":           shipment.Revision,
				"tracking_present":   shipment.TrackingCode != "",
				"cod_amount_vnd":     shipment.CODAmountVND,
				"fee_payer":          shipment.FeePayer,
			},
		}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *Repository) GetReturnShipment(ctx context.Context, id uuid.UUID) (*domain.ReturnShipment, error) {
	return scanReturnShipment(r.pool.QueryRow(ctx, selectReturnShipment+` WHERE id=$1`, id))
}

func (r *Repository) BindAction(ctx context.Context, shipmentID uuid.UUID, action, idempotencyKey, requestHash string) error {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO shipment_action_idempotency (idempotency_key, shipment_id, action_type, request_hash)
		VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, idempotencyKey, shipmentID, action, requestHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var existingShipmentID uuid.UUID
	var existingAction, existingHash string
	err = r.pool.QueryRow(ctx, `
		SELECT shipment_id, action_type, request_hash FROM shipment_action_idempotency
		WHERE idempotency_key=$1 OR (shipment_id=$2 AND action_type=$3)
		LIMIT 1`, idempotencyKey, shipmentID, action).Scan(&existingShipmentID, &existingAction, &existingHash)
	if err != nil {
		return err
	}
	if existingShipmentID != shipmentID || existingAction != action || existingHash != requestHash {
		return domain.ErrIdempotencyConflict
	}
	var existingKey string
	if err := r.pool.QueryRow(ctx, `SELECT idempotency_key FROM shipment_action_idempotency WHERE shipment_id=$1 AND action_type=$2`, shipmentID, action).Scan(&existingKey); err != nil {
		return err
	}
	if existingKey != idempotencyKey {
		return domain.ErrIdempotencyConflict
	}
	return nil
}

func (r *Repository) Save(ctx context.Context, shipment *domain.Shipment, expectedRevision int64, tracking *domain.TrackingEvent, event *domain.DomainEvent) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := saveShipmentTx(ctx, tx, shipment, expectedRevision, tracking, event); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func saveShipmentTx(ctx context.Context, tx pgx.Tx, shipment *domain.Shipment, expectedRevision int64, tracking *domain.TrackingEvent, event *domain.DomainEvent) error {
	if shipment.Status == domain.StatusHandedOver {
		// Assignment and acceptance writers take this same shipment lock first.
		// Keep it through the acceptance check, revision and outbox commit so a
		// reassignment cannot invalidate the current driver's receipt mid-handover.
		var carrierCode string
		var currentStatus domain.ShipmentStatus
		var revision int64
		err := tx.QueryRow(ctx, `SELECT carrier_code,status,revision FROM shipments WHERE id=$1 FOR UPDATE`, shipment.ID).Scan(&carrierCode, &currentStatus, &revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrShipmentNotFound
		}
		if err != nil {
			return err
		}
		if revision != expectedRevision {
			return domain.ErrConcurrentUpdate
		}
		if carrierCode == "INTERNAL" && currentStatus != domain.StatusHandedOver {
			var accepted bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS (
				SELECT 1 FROM internal_deliveries d
				JOIN internal_delivery_acceptances a ON a.shipment_id=d.shipment_id
				AND a.driver_id=d.driver_id AND a.assignment_version=d.version
				WHERE d.shipment_id=$1)`, shipment.ID).Scan(&accepted); err != nil {
				return err
			}
			if !accepted {
				return fmt.Errorf("%w: current assignment must be accepted before handover", domain.ErrInvalidTransition)
			}
		}
	}
	if tracking != nil {
		tag, insertErr := tx.Exec(ctx, `
			INSERT INTO tracking_events (
				id, shipment_id, external_event_id, carrier_code, provider_status_code,
				provider_status_label, mapped_status, mapping_result, location,
				public_description, internal_note, event_at, received_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			ON CONFLICT (carrier_code, external_event_id) DO NOTHING`,
			tracking.ID, tracking.ShipmentID, tracking.ExternalEventID, tracking.CarrierCode,
			tracking.ProviderStatusCode, tracking.ProviderStatusLabel, tracking.MappedStatus,
			tracking.MappingResult, tracking.Location, tracking.PublicDescription,
			tracking.InternalNote, tracking.EventAt, tracking.ReceivedAt)
		if insertErr != nil {
			return insertErr
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrDuplicateEvent
		}
	}

	if shipment.Revision != expectedRevision {
		tag, updateErr := tx.Exec(ctx, `
			UPDATE shipments SET
				carrier_order_id=$2, tracking_code=$3, label_reference=$4, status=$5,
				provider_estimated_fee_vnd=$6, actual_fee_vnd=$7, failure_code=$8,
				failure_reason=$9, estimated_pickup_at=$10, estimated_delivery_at=$11,
				handed_over_at=$12, delivered_at=$13, last_event_at=$14, updated_at=$15, revision=$16
			WHERE id=$1 AND revision=$17`,
			shipment.ID, shipment.CarrierOrderID, shipment.TrackingCode, shipment.LabelReference,
			shipment.Status, shipment.ProviderEstimatedFeeVND, shipment.ActualFeeVND,
			shipment.FailureCode, shipment.FailureReason, shipment.EstimatedPickupAt,
			shipment.EstimatedDeliveryAt, shipment.HandedOverAt, shipment.DeliveredAt,
			shipment.LastEventAt, shipment.UpdatedAt, shipment.Revision, expectedRevision)
		if updateErr != nil {
			return updateErr
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrConcurrentUpdate
		}
	}

	if event != nil {
		if revision, ok := domain.NewShipmentRevision(shipment, *event); ok {
			_, insertRevisionErr := tx.Exec(ctx, `
				INSERT INTO shipment_revisions (
					shipment_id, resource_version, order_id, package_id, ready_generation,
					kind, seal_code, occurred_at, settlement_verified
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
				revision.ShipmentID, revision.ResourceVersion, revision.OrderID, revision.PackageID,
				revision.ReadyGeneration, revision.Kind, revision.SealCode, revision.OccurredAt,
				revision.SettlementVerified)
			if insertRevisionErr != nil {
				return insertRevisionErr
			}
		}
		payload, marshalErr := json.Marshal(event)
		if marshalErr != nil {
			return marshalErr
		}
		_, insertErr := tx.Exec(ctx, `
			INSERT INTO outbox_events (id, aggregate_id, aggregate_type, event_type, topic, partition_key, payload, occurred_at)
			VALUES ($1,$2,'shipment',$3,$4,$5,$6,$7)`,
			event.ID, event.AggregateID, event.Type, event.Topic, event.AggregateID.String(), payload, event.OccurredAt)
		if insertErr != nil {
			return insertErr
		}
		if insertErr = audit.Record(ctx, tx, audit.Entry{
			EntityType:   "SHIPMENT",
			EntityID:     shipment.ID.String(),
			ActorID:      "shipping-service",
			ActorRole:    "SERVICE",
			Action:       shipmentAuditAction(domain.ShipmentStatus(event.Data.Status)),
			Outcome:      "SUCCESS",
			ChangeReason: shipment.FailureCode,
			RequestID:    event.ID.String(),
			At:           event.OccurredAt,
			Details: map[string]any{
				"shipment_id":      shipment.ID.String(),
				"order_id":         shipment.OrderID,
				"package_id":       shipment.PackageID,
				"carrier_code":     shipment.CarrierCode,
				"status":           string(shipment.Status),
				"previous_status":  event.Data.Status,
				"event_type":       event.Type,
				"revision":         shipment.Revision,
				"tracking_present": shipment.TrackingCode != "",
				"failure_code":     shipment.FailureCode,
			},
		}); insertErr != nil {
			return insertErr
		}
	}
	return nil
}

func shipmentAuditAction(status domain.ShipmentStatus) string {
	switch status {
	case domain.StatusCancelled:
		return "SHIPMENT_CANCEL"
	case domain.StatusCreated, domain.StatusCreating:
		return "SHIPMENT_CREATE"
	default:
		return "SHIPMENT_STATUS_CHANGE"
	}
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Shipment, error) {
	return scanShipment(r.pool.QueryRow(ctx, selectShipment+` WHERE id=$1`, id))
}

func (r *Repository) GetRevision(ctx context.Context, shipmentID uuid.UUID, resourceVersion int64) (*domain.ShipmentRevision, error) {
	var revision domain.ShipmentRevision
	err := r.pool.QueryRow(ctx, `
		SELECT shipment_id, order_id, package_id, resource_version, ready_generation,
		       kind, seal_code, occurred_at, settlement_verified
		FROM shipment_revisions
		WHERE shipment_id=$1 AND resource_version=$2`, shipmentID, resourceVersion).Scan(
		&revision.ShipmentID, &revision.OrderID, &revision.PackageID, &revision.ResourceVersion,
		&revision.ReadyGeneration, &revision.Kind, &revision.SealCode, &revision.OccurredAt,
		&revision.SettlementVerified)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrShipmentRevisionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &revision, nil
}

func (r *Repository) GetByTracking(ctx context.Context, carrierCode, trackingCode string) (*domain.Shipment, error) {
	s, err := scanShipment(r.pool.QueryRow(ctx, selectShipment+` WHERE carrier_code=$1 AND tracking_code=$2`, carrierCode, trackingCode))
	if errors.Is(err, domain.ErrShipmentNotFound) {
		return nil, domain.ErrTrackingNotFound
	}
	return s, err
}

func (r *Repository) getByIdempotencyKey(ctx context.Context, key string) (*domain.Shipment, error) {
	return scanShipment(r.pool.QueryRow(ctx, selectShipment+` WHERE idempotency_key=$1`, key))
}

func (r *Repository) ListByOrder(ctx context.Context, orderID string) ([]domain.Shipment, error) {
	rows, err := r.pool.Query(ctx, selectShipment+` WHERE order_id=$1 ORDER BY created_at`, orderID)
	if err != nil {
		return nil, err
	}
	return scanShipments(rows)
}

func (r *Repository) List(ctx context.Context, filter application.ListFilter) ([]domain.Shipment, error) {
	rows, err := r.pool.Query(ctx, selectShipment+`
		WHERE ($1='' OR status=$1)
		  AND ($2='' OR carrier_code=$2)
		  AND ($3='' OR order_id=$3)
		ORDER BY updated_at DESC LIMIT $4 OFFSET $5`,
		filter.Status, filter.CarrierCode, filter.OrderID, filter.Limit, filter.Offset)
	if err != nil {
		return nil, err
	}
	return scanShipments(rows)
}

func (r *Repository) TrackingTimeline(ctx context.Context, shipmentID uuid.UUID) ([]domain.TrackingEvent, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, shipment_id, external_event_id, carrier_code, provider_status_code,
		       provider_status_label, mapped_status, mapping_result, location,
		       public_description, internal_note, event_at, received_at
		FROM tracking_events WHERE shipment_id=$1 ORDER BY event_at, received_at`, shipmentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.TrackingEvent, 0)
	for rows.Next() {
		var event domain.TrackingEvent
		if err := rows.Scan(&event.ID, &event.ShipmentID, &event.ExternalEventID, &event.CarrierCode,
			&event.ProviderStatusCode, &event.ProviderStatusLabel, &event.MappedStatus,
			&event.MappingResult, &event.Location, &event.PublicDescription, &event.InternalNote,
			&event.EventAt, &event.ReceivedAt); err != nil {
			return nil, err
		}
		result = append(result, event)
	}
	return result, rows.Err()
}

const selectShipment = `SELECT
	id, shipment_number, order_id, package_id, seal_code, carrier_code, service_code,
	carrier_order_id, tracking_code, label_reference, status, recipient, parcel,
	cod_amount_vnd, checkout_fee_vnd, quote_id, ready_generation, items_digest,
	order_snapshot_version, packing_task_id, packing_task_version, packed_at,
	event_version, provider_estimated_fee_vnd, actual_fee_vnd,
	failure_code, failure_reason, estimated_pickup_at, estimated_delivery_at,
	handed_over_at, delivered_at, last_event_at, created_at, updated_at, revision
FROM shipments`

const selectQuote = `SELECT
	quote_id, idempotency_key, contract_version, request_hash, destination, parcel,
	preferred_carrier, requested_service, origin_warehouse_id, carrier_code,
	service_code, service_name, fee_vnd, estimated_delivery_at, expires_at,
	created_at, quote_version
FROM shipping_quotes`

const selectReturnShipment = `SELECT
	id, shipment_number, return_case_id, order_id, package_id, carrier_code, service_code,
	carrier_order_id, tracking_code, status, pickup_address, destination, parcel,
	cod_amount_vnd, fee_payer, provider_estimated_fee_vnd, reason_code, shipping_notes,
	failure_code, failure_reason, created_at, updated_at, revision
FROM return_shipments`

type rowScanner interface{ Scan(...any) error }

func scanQuote(row rowScanner) (*domain.ShippingQuote, error) {
	var quote domain.ShippingQuote
	var destination, parcel []byte
	err := row.Scan(&quote.ID, &quote.IdempotencyKey, &quote.ContractVersion, &quote.RequestHash,
		&destination, &parcel, &quote.PreferredCarrier, &quote.RequestedService,
		&quote.OriginWarehouseID, &quote.CarrierCode, &quote.ServiceCode, &quote.ServiceName,
		&quote.FeeVND, &quote.EstimatedDeliveryAt, &quote.ExpiresAt, &quote.CreatedAt, &quote.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrQuoteNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(destination, &quote.Destination); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(parcel, &quote.Parcel); err != nil {
		return nil, err
	}
	return &quote, nil
}

func scanShipment(row rowScanner) (*domain.Shipment, error) {
	var shipment domain.Shipment
	var recipient, parcel []byte
	err := row.Scan(&shipment.ID, &shipment.ShipmentNumber, &shipment.OrderID, &shipment.PackageID,
		&shipment.SealCode, &shipment.CarrierCode, &shipment.ServiceCode, &shipment.CarrierOrderID,
		&shipment.TrackingCode, &shipment.LabelReference, &shipment.Status, &recipient, &parcel,
		&shipment.CODAmountVND, &shipment.CheckoutFeeVND, &shipment.QuoteID,
		&shipment.ReadyGeneration, &shipment.ItemsDigest, &shipment.OrderSnapshotVersion,
		&shipment.PackingTaskID, &shipment.PackingTaskVersion, &shipment.PackedAt,
		&shipment.EventVersion,
		&shipment.ProviderEstimatedFeeVND,
		&shipment.ActualFeeVND, &shipment.FailureCode, &shipment.FailureReason,
		&shipment.EstimatedPickupAt, &shipment.EstimatedDeliveryAt, &shipment.HandedOverAt,
		&shipment.DeliveredAt, &shipment.LastEventAt, &shipment.CreatedAt, &shipment.UpdatedAt,
		&shipment.Revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrShipmentNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(recipient, &shipment.Recipient); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(parcel, &shipment.Parcel); err != nil {
		return nil, err
	}
	return &shipment, nil
}

func scanReturnShipment(row rowScanner) (*domain.ReturnShipment, error) {
	var shipment domain.ReturnShipment
	var pickup, destination, parcel []byte
	err := row.Scan(&shipment.ID, &shipment.ShipmentNumber, &shipment.ReturnCaseID,
		&shipment.OrderID, &shipment.PackageID, &shipment.CarrierCode, &shipment.ServiceCode,
		&shipment.CarrierOrderID, &shipment.TrackingCode, &shipment.Status, &pickup,
		&destination, &parcel, &shipment.CODAmountVND, &shipment.FeePayer,
		&shipment.ProviderEstimatedFeeVND, &shipment.ReasonCode, &shipment.ShippingNotes, &shipment.FailureCode,
		&shipment.FailureReason, &shipment.CreatedAt, &shipment.UpdatedAt, &shipment.Revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrReturnShipmentNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(pickup, &shipment.PickupAddress); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(destination, &shipment.Destination); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(parcel, &shipment.Parcel); err != nil {
		return nil, err
	}
	return &shipment, nil
}

func scanShipments(rows pgx.Rows) ([]domain.Shipment, error) {
	defer rows.Close()
	result := make([]domain.Shipment, 0)
	for rows.Next() {
		shipment, err := scanShipment(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, *shipment)
	}
	return result, rows.Err()
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
