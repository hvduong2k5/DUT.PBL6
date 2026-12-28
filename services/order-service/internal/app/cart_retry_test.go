package app

import (
	"context"
	"testing"

	"github.com/omamx/order-service/internal/domain"
	"github.com/redis/go-redis/v9"
)

// Simulate a watched key being refreshed without changing the cart revision.
// Failed transactions never reach Redis, just as with an aborted EXEC.
type cartRetryHook struct{ attempts int }

func (*cartRetryHook) DialHook(next redis.DialHook) redis.DialHook          { return next }
func (*cartRetryHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook { return next }
func (h *cartRetryHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		if len(cmds) > 0 && cmds[0].Name() == "multi" {
			h.attempts++
			if h.attempts <= 2 {
				return redis.TxFailedErr
			}
		}
		return next(ctx, cmds)
	}
}

func TestCartAddRetainsOriginalDeltaOnWatchRetry(t *testing.T) {
	svc, p := cartTestService(t, nil)
	hook := &cartRetryHook{}
	svc.Redis.AddHook(hook)
	ctx := context.Background()
	cart, err := svc.MutateCart(ctx, p, "MX-500", 1, 3, true)
	if err != nil {
		t.Fatal(err)
	}
	if hook.attempts != 3 {
		t.Fatalf("expected two conflicts and a commit, got %d attempts", hook.attempts)
	}
	stored, err := svc.Cart(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range []domain.Cart{cart, stored} {
		if result.Revision != 4 || len(result.Items) != 1 || result.Items[0].Quantity != 3 {
			t.Fatalf("expected two existing units plus one at revision 4, got %+v", result)
		}
	}
}
