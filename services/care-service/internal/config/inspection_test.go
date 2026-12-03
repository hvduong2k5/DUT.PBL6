package config

import (
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestInspectionGateAndSeparateCredential(t *testing.T) {
	t.Setenv("CARE_INTERNAL_TOKEN", "test-gateway")
	t.Setenv("CARE_RETURN_INSPECTION_REQUESTS_ENABLED", "false")
	t.Setenv("CARE_INVENTORY_INSPECTION_ORIGIN", "")
	t.Setenv("CARE_INVENTORY_INSPECTION_TOKEN", "")
	c, e := Load()
	require.NoError(t, e)
	require.False(t, c.ReturnInspectionRequestsEnabled)
	require.False(t, c.ReturnCustodyReadEnabled)
	t.Setenv("CARE_RETURN_CUSTODY_READ_ENABLED", "true")
	_, e = Load()
	require.Error(t, e)
	t.Setenv("CARE_RETURN_CUSTODY_READ_ENABLED", "false")
	t.Setenv("CARE_RETURN_INSPECTION_REQUESTS_ENABLED", "true")
	_, e = Load()
	require.Error(t, e)
	t.Setenv("CARE_OIDC_ISSUER", "https://issuer.test/realm")
	t.Setenv("CARE_OIDC_JWKS_URL", "https://issuer.test/jwks")
	t.Setenv("CARE_INVENTORY_INSPECTION_ORIGIN", "http://inventory.internal:8013")
	t.Setenv("CARE_INVENTORY_INSPECTION_TOKEN", strings.Repeat("i", 32))
	_, e = Load()
	require.Error(t, e)
	t.Setenv("CARE_INVENTORY_INSPECTION_ALLOW_INSECURE_HTTP", "true")
	c, e = Load()
	require.NoError(t, e)
	require.True(t, c.ReturnInspectionRequestsEnabled)
	t.Setenv("CARE_RETURN_INSPECTION_REQUESTS_ENABLED", "false")
	t.Setenv("CARE_RETURN_CUSTODY_READ_ENABLED", "true")
	c, e = Load()
	require.NoError(t, e)
	require.True(t, c.ReturnCustodyReadEnabled)
	require.False(t, c.ReturnInspectionRequestsEnabled)
	t.Setenv("CARE_INTERNAL_TOKEN", strings.Repeat("i", 32))
	_, e = Load()
	require.Error(t, e)
	t.Setenv("CARE_RETURN_INSPECTION_REQUESTS_ENABLED", "yes")
	_, e = Load()
	require.Error(t, e)
}
