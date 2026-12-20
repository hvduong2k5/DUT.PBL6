package config

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestExaminationReadIndependentGate(t *testing.T) {
	t.Setenv("CARE_INTERNAL_TOKEN", "test-gateway")
	t.Setenv("CARE_RETURN_EXAMINATION_READ_ENABLED", "")
	t.Setenv("CARE_RETURN_EXAMINATION_EVENTS_ENABLED", "false")
	t.Setenv("CARE_RETURN_CUSTODY_READ_ENABLED", "false")
	t.Setenv("CARE_RETURN_INSPECTION_REQUESTS_ENABLED", "false")
	t.Setenv("CARE_INVENTORY_INSPECTION_ORIGIN", "")
	t.Setenv("CARE_INVENTORY_INSPECTION_TOKEN", "")
	t.Setenv("CARE_OIDC_ISSUER", "")
	c, err := Load()
	require.NoError(t, err)
	require.False(t, c.ReturnExaminationReadEnabled)
	t.Setenv("CARE_RETURN_EXAMINATION_READ_ENABLED", "yes")
	_, err = Load()
	require.Error(t, err)
	t.Setenv("CARE_RETURN_EXAMINATION_READ_ENABLED", "true")
	_, err = Load()
	require.Error(t, err)
	t.Setenv("CARE_OIDC_ISSUER", "https://issuer.test/realm")
	t.Setenv("CARE_OIDC_JWKS_URL", "https://issuer.test/jwks")
	c, err = Load()
	require.NoError(t, err)
	require.True(t, c.ReturnExaminationReadEnabled)
	require.False(t, c.ReturnExaminationEventsEnabled)
	require.Empty(t, c.InventoryInspectionOrigin)
	require.Empty(t, c.InventoryInspectionToken)
}
