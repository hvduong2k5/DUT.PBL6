package persistence

import (
	"context"
	"github.com/google/uuid"
	"testing"
	"time"
)

func TestCODRequiresScopedFreshActorAndValidStatement(t *testing.T) {
	p := Payment{Connection: "test", Receiver: "test"}
	ctx := context.Background()
	for _, tt := range []struct {
		name               string
		read, write, scope bool
		mfa                time.Time
		want               error
	}{
		{"missing read", false, true, true, time.Now(), ErrForbidden},
		{"missing write", true, false, true, time.Now(), ErrForbidden},
		{"wrong scope", true, true, false, time.Now(), ErrForbidden},
		{"missing OTP", true, true, true, time.Time{}, ErrForbidden},
		{"expired OTP", true, true, true, time.Now().Add(-16 * time.Minute), ErrForbidden},
		{"missing fields", true, true, true, time.Now(), ErrInput},
	} {
		t.Run(tt.name, func(t *testing.T) {
			actor := PaymentActor{ID: uuid.NewString(), Connection: p.Connection, Permissions: map[string]bool{"payment.reconciliation.read": tt.read, "payment.reconciliation.manage": tt.write}, MFA: tt.mfa}
			if tt.scope {
				actor.Receivers = []string{p.Receiver}
			}
			if replay, err := p.SettleCOD(ctx, actor, CODCommand{}, "", true); err != tt.want || replay {
				t.Fatalf("got %v replay=%v", err, replay)
			}
		})
	}
}
