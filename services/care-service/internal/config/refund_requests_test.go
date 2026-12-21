package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRefundRequestConfigurationIsDefaultOffAndNeedsItsOwnCredential(t *testing.T) {
	t.Setenv("CARE_INTERNAL_TOKEN", strings.Repeat("g", 32))
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("CARE_RETURN_ADMISSIONS_ENABLED", "false")
	t.Setenv("CARE_ORDER_SERVICE_BASE_URL", "https://order.invalid")
	t.Setenv("CARE_ORDER_INTERNAL_TOKEN", strings.Repeat("r", 32))
	t.Setenv("CARE_ORDER_HOLD_READER_TOKEN", "")
	t.Setenv("CARE_ORDER_OWNERSHIP_TOKEN", "")
	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.RefundRequestsEnabled)

	t.Setenv("CARE_REFUND_REQUESTS_ENABLED", "true")
	for _, token := range []string{"", "short", strings.Repeat("g", 32), strings.Repeat("r", 32)} {
		t.Setenv("CARE_ORDER_REFUND_TOKEN", token)
		_, err = Load()
		require.Error(t, err, token)
	}
	t.Setenv("CARE_ORDER_REFUND_TOKEN", strings.Repeat("f", 32))
	cfg, err = Load()
	require.NoError(t, err)
	require.True(t, cfg.RefundRequestsEnabled)

	t.Setenv("CARE_ORDER_HOLD_READER_TOKEN", strings.Repeat("f", 32))
	_, err = Load()
	require.Error(t, err, "token reused across Order credentials")
}
