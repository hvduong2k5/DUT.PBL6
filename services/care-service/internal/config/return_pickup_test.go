package config

import (
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestReturnPickupRecoveryRequiresExplicitConfiguration(t *testing.T) {
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("CARE_INTERNAL_TOKEN", strings.Repeat("g", 32))
	t.Setenv("CARE_RETURN_ADMISSIONS_ENABLED", "false")
	t.Setenv("CARE_ORDER_SERVICE_BASE_URL", "")
	t.Setenv("CARE_ORDER_INTERNAL_TOKEN", "")
	t.Setenv("CARE_SHIPPING_SERVICE_BASE_URL", "")
	t.Setenv("CARE_SHIPPING_INTERNAL_TOKEN", "")
	t.Setenv("CARE_RETURN_PICKUP_RECOVERY_ENABLED", "")
	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.ReturnPickupRecoveryEnabled)
	for _, flag := range []string{"TRUE", "typo", " true "} {
		t.Setenv("CARE_RETURN_PICKUP_RECOVERY_ENABLED", flag)
		_, err = Load()
		require.Error(t, err)
	}
	t.Setenv("CARE_RETURN_PICKUP_RECOVERY_ENABLED", "true")
	_, err = Load()
	require.Error(t, err)
	t.Setenv("CARE_SHIPPING_SERVICE_BASE_URL", "https://shipping.invalid")
	t.Setenv("CARE_SHIPPING_INTERNAL_TOKEN", "short")
	_, err = Load()
	require.Error(t, err)
	t.Setenv("CARE_SHIPPING_INTERNAL_TOKEN", strings.Repeat("s", 32))
	cfg, err = Load()
	require.NoError(t, err)
	require.True(t, cfg.ReturnPickupRecoveryEnabled)
}
