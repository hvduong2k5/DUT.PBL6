package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReturnAdmissionConfigurationFailsClosed(t *testing.T) {
	t.Setenv("CARE_INTERNAL_TOKEN", strings.Repeat("g", 32))
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("CARE_RETURN_ADMISSIONS_ENABLED", "false")
	t.Setenv("CARE_RETURN_INTAKE_OPTIONS_ENABLED", "")
	t.Setenv("CARE_ORDER_SERVICE_BASE_URL", "")
	t.Setenv("CARE_ORDER_INTERNAL_TOKEN", "")
	t.Setenv("CARE_SHIPPING_SERVICE_BASE_URL", "")
	t.Setenv("CARE_SHIPPING_INTERNAL_TOKEN", "")
	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.ReturnAdmissionsEnabled)
	require.False(t, cfg.ReturnIntakeOptionsEnabled)
	t.Setenv("CARE_RETURN_ADMISSIONS_ENABLED", "typo")
	_, err = Load()
	require.Error(t, err)
	t.Setenv("CARE_RETURN_ADMISSIONS_ENABLED", "true")
	_, err = Load()
	require.Error(t, err)
	t.Setenv("CARE_ORDER_SERVICE_BASE_URL", "https://order.invalid")
	t.Setenv("CARE_ORDER_INTERNAL_TOKEN", strings.Repeat("r", 32))
	for _, token := range []string{"short", strings.Repeat("g", 32), strings.Repeat("r", 32)} {
		t.Setenv("CARE_ORDER_ADMISSION_TOKEN", token)
		_, err = Load()
		require.Error(t, err)
	}
	t.Setenv("CARE_ORDER_ADMISSION_TOKEN", strings.Repeat("w", 32))
	_, err = Load()
	require.NoError(t, err)
	t.Setenv("CARE_ORDER_HOLD_READER_TOKEN", strings.Repeat("w", 32))
	_, err = Load()
	require.Error(t, err)
}
