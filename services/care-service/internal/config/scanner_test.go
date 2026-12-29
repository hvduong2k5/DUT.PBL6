package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func productionSettings(t *testing.T) {
	t.Helper()
	for k, v := range map[string]string{
		"ENVIRONMENT": "production", "CARE_INTERNAL_TOKEN": "isolated-production-token-32-bytes",
		"CARE_OIDC_ISSUER": "https://identity.example.test/realms/omama",
		"DATABASE_URL": "postgres://db/care", "KAFKA_BROKERS": "bus:9092",
		"S3_USE_SSL": "true", "S3_AUTO_CREATE_BUCKET": "false", "S3_ENDPOINT": "storage:9000",
		"S3_PUBLIC_ENDPOINT": "uploads.example.test", "S3_BUCKET": "private",
		"S3_ACCESS_KEY": "test-worker", "S3_SECRET_KEY": "isolated-test-secret",
		"SCANNER_MODE": "clamav", "CLAMAV_NETWORK": "unix", "CLAMAV_ADDRESS": "/run/clamav/clamd.sock",
		"CLAMAV_MAX_SIGNATURE_AGE": "",
	} {
		t.Setenv(k, v)
	}
}

func TestProductionMediaConfiguration(t *testing.T) {
	productionSettings(t)
	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, 72*time.Hour, cfg.ClamAV.MaxSignatureAge)
	for k, v := range map[string]string{
		"CARE_INTERNAL_TOKEN": "short", "S3_USE_SSL": "false", "S3_AUTO_CREATE_BUCKET": "true",
		"S3_ACCESS_KEY": "carelocaladmin", "S3_SECRET_KEY": "minioadmin", "S3_PUBLIC_ENDPOINT": "",
		"DATABASE_URL": "", "KAFKA_BROKERS": "", "S3_BUCKET": "", "S3_ENDPOINT": "",
	} {
		t.Run(k, func(t *testing.T) { t.Setenv(k, v); _, err := Load(); require.Error(t, err) })
	}
	t.Setenv("ENVIRONMENT", "prod")
	for _, v := range []string{"0s", "invalid", "73h"} {
		t.Setenv("CLAMAV_MAX_SIGNATURE_AGE", v)
		_, err = Load()
		require.Error(t, err)
	}
	t.Setenv("CLAMAV_MAX_SIGNATURE_AGE", "24h")
	cfg, err = Load()
	require.NoError(t, err)
	require.Equal(t, 24*time.Hour, cfg.ClamAV.MaxSignatureAge)
}

func TestProductionScannerSelection(t *testing.T) {
	productionSettings(t)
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
