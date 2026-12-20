package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCustomerCreateRequiresIndependentRecoveryGates(t *testing.T) {
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("CARE_INTERNAL_TOKEN", strings.Repeat("g", 32))
	t.Setenv("CARE_CUSTOMER_RETURN_CREATE_ENABLED", "")
	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.CustomerReturnCreateEnabled)
	t.Setenv("CARE_CUSTOMER_RETURN_CREATE_ENABLED", "yes")
	_, err = Load()
	require.ErrorContains(t, err, "must be true or false")
	t.Setenv("CARE_CUSTOMER_RETURN_CREATE_ENABLED", "true")
	_, err = Load()
	require.ErrorContains(t, err, "Customer Return create requires")
	for key, value := range map[string]string{
		"CARE_RETURN_ADMISSIONS_ENABLED": "true", "CARE_CUSTOMER_INTAKE_HISTORY_ENABLED": "true",
		"CARE_RETURN_INTAKE_CANCELLATIONS_ENABLED": "true", "CARE_RETURN_CANCELLATION_PROOFS_ENABLED": "true",
		"CARE_OIDC_ISSUER": "https://identity.test/realms/test", "CARE_ORDER_SERVICE_BASE_URL": "http://order.test",
		"CARE_ORDER_INTERNAL_TOKEN": strings.Repeat("r", 32), "CARE_ORDER_ADMISSION_TOKEN": strings.Repeat("w", 32),
	} {
		t.Setenv(key, value)
	}
	cfg, err = Load()
	require.NoError(t, err)
	require.True(t, cfg.CustomerReturnCreateEnabled)
	for _, key := range []string{"CARE_RETURN_ADMISSIONS_ENABLED", "CARE_CUSTOMER_INTAKE_HISTORY_ENABLED", "CARE_RETURN_INTAKE_CANCELLATIONS_ENABLED", "CARE_RETURN_CANCELLATION_PROOFS_ENABLED", "CARE_OIDC_ISSUER"} {
		prior := map[string]string{"CARE_OIDC_ISSUER": "https://identity.test/realms/test"}[key]
		if prior == "" {
			prior = "true"
		}
		t.Setenv(key, "")
		_, err = Load()
		require.ErrorContains(t, err, "Customer Return create requires")
		t.Setenv(key, prior)
	}
}
