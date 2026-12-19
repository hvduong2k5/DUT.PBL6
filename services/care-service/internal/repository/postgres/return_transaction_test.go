package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/stretchr/testify/require"
)

func TestReturnTransactionRetryOnlyRetriesKnownAborts(t *testing.T) {
	for _, code := range []string{"40001", "40P01", "23505", "08006"} {
		t.Run(code, func(t *testing.T) {
			calls := 0
			original := fmt.Errorf("database operation: %w", &pgconn.PgError{Code: code})
			_, _, err := retryReturnTransaction(context.Background(), func() (careReturns.Case, bool, error) {
				calls++
				return careReturns.Case{}, false, original
			})
			if code == "40001" || code == "40P01" {
				require.Equal(t, 3, calls)
				require.ErrorIs(t, err, domain.ErrConflict)
			} else {
				require.Equal(t, 1, calls)
				require.ErrorIs(t, err, original)
			}
		})
	}
	calls := 0
	_, applied, err := retryReturnTransaction(context.Background(), func() (careReturns.Case, bool, error) {
		calls++
		if calls == 1 {
			return careReturns.Case{}, false, &pgconn.PgError{Code: "40001"}
		}
		return careReturns.Case{}, true, nil
	})
	require.NoError(t, err)
	require.True(t, applied)
	require.Equal(t, 2, calls)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = retryReturnTransaction(ctx, func() (careReturns.Case, bool, error) {
		t.Fatal("canceled context must not start a transaction")
		return careReturns.Case{}, false, errors.New("unreachable")
	})
	require.ErrorIs(t, err, context.Canceled)
}
