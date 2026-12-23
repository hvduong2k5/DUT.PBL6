package domain

import (
	"errors"
	"math"
	"strings"

	"github.com/google/uuid"
	"unicode/utf8"
)

var ErrSelfHandover = errors.New("driver cannot attest warehouse handover")

type WarehouseHandover struct {
	ShipmentID, ActorID                 uuid.UUID
	AssignmentVersion, ExpectedRevision int64
	SealCode, IdempotencyKey            string
}

func (c WarehouseHandover) Validate() error {
	if c.AssignmentVersion < 1 || c.ExpectedRevision < 1 || c.ExpectedRevision == math.MaxInt64 || len(c.IdempotencyKey) < 16 || utf8.RuneCountInString(c.SealCode) > 128 || strings.TrimSpace(c.SealCode) != c.SealCode || strings.ContainsFunc(c.IdempotencyKey, func(r rune) bool { return r < 33 || r > 126 }) {
		return ErrInvalidShipment
	}
	return c.asCommand().Validate()
}

// The seal is used only for validation and hashing. Never persist it in tracking or audit notes.
func (c WarehouseHandover) asCommand() AssignInternalDelivery {
	return AssignInternalDelivery{ShipmentID: c.ShipmentID, ActorID: c.ActorID, DriverID: c.ActorID, ExpectedVersion: c.AssignmentVersion, Reason: c.SealCode, IdempotencyKey: c.IdempotencyKey}
}
func (c WarehouseHandover) RequestHash() string {
	return ProgressInternalDelivery{ShipmentID: c.ShipmentID, ActorID: c.ActorID, AssignmentVersion: c.AssignmentVersion, ExpectedRevision: c.ExpectedRevision, Status: StatusHandedOver, Reason: c.SealCode}.RequestHash()
}
