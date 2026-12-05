package config

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestProductionScannerSelection(t *testing.T) {
	t.Setenv("CARE_INTERNAL_TOKEN", "test-gateway")
	t.Setenv("ENVIRONMENT", "production")
	t.Setenv("SCANNER_MODE", "noop")
	_, err := Load()
	require.Error(t, err)
	t.Setenv("SCANNER_MODE", "clamav")
	t.Setenv("CLAMAV_NETWORK", "unix")
	t.Setenv("CLAMAV_ADDRESS", "")
	_, err = Load()
	require.Error(t, err)
	t.Setenv("CLAMAV_ADDRESS", "/run/clamav/clamd.sock")
	_, err = Load()
	require.NoError(t, err)
	t.Setenv("CLAMAV_NETWORK", "tcp")
	t.Setenv("CLAMAV_ADDRESS", "clamav.internal:3310")
	t.Setenv("CLAMAV_ALLOW_INSECURE_TCP", "false")
	_, err = Load()
	require.Error(t, err)
	t.Setenv("CLAMAV_ALLOW_INSECURE_TCP", "true")
	_, err = Load()
	require.NoError(t, err)
}
