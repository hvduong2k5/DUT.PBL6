package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCustomerIntakeHistoryDefaultsClosedWithoutEnablingWriters(t *testing.T) {
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("CARE_INTERNAL_TOKEN", strings.Repeat("g", 32))
	t.Setenv("CARE_CUSTOMER_INTAKE_HISTORY_ENABLED", "")
	t.Setenv("CARE_RETURN_ADMISSIONS_ENABLED", "false")
	t.Setenv("CARE_RETURN_PICKUP_RECOVERY_ENABLED", "false")
	t.Setenv("CARE_RETURN_PICKUP_OPERATIONS_ENABLED", "false")
	t.Setenv("CARE_RETURN_INTAKE_OPTIONS_ENABLED", "false")
	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.CustomerIntakeHistoryEnabled)
	t.Setenv("CARE_CUSTOMER_INTAKE_HISTORY_ENABLED", "typo")
	_, err = Load()
	require.Error(t, err)
	t.Setenv("CARE_CUSTOMER_INTAKE_HISTORY_ENABLED", "true")
	cfg, err = Load()
	require.NoError(t, err)
	require.True(t, cfg.CustomerIntakeHistoryEnabled)
	require.False(t, cfg.ReturnAdmissionsEnabled)
}
