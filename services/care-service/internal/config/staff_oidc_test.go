package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProductionRequiresStaffOIDCIssuer(t *testing.T) {
	productionSettings(t)
	t.Setenv("CARE_OIDC_ISSUER", "")
	_, err := Load()
	require.ErrorContains(t, err, "CARE_OIDC_ISSUER is required in production")
}
