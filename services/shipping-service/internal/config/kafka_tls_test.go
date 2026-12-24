package config

import (
	"os"
	"testing"
)

func TestKafkaTLSConfiguration(t *testing.T) {
	for _, suffix := range []string{"TLS_ENABLED", "CA_FILE", "CERT_FILE", "KEY_FILE"} {
		t.Setenv("SHIPPING_KAFKA_"+suffix, "")
	}
	if cfg, err := loadKafkaTLS(); err != nil || cfg != nil {
		t.Fatal("legacy listener should remain unchanged")
	}
	for _, tc := range []struct{ enabled, ca, cert, key string }{
		{"treu", "", "", ""},
		{"true", "", "", ""},
		{"true", "missing", "client", ""},
		{"true", "missing", "", "client"},
		{"true", "missing", "", ""},
		{"false", "ca", "", ""},
		{"", "", "client", "key"},
	} {
		t.Setenv("SHIPPING_KAFKA_TLS_ENABLED", tc.enabled)
		t.Setenv("SHIPPING_KAFKA_CA_FILE", tc.ca)
		t.Setenv("SHIPPING_KAFKA_CERT_FILE", tc.cert)
		t.Setenv("SHIPPING_KAFKA_KEY_FILE", tc.key)
		if _, err := loadKafkaTLS(); err == nil {
			t.Errorf("accepted invalid configuration: %v", tc)
		}
	}
	bad := t.TempDir() + "/ca.pem"
	if err := os.WriteFile(bad, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHIPPING_KAFKA_TLS_ENABLED", "true")
	t.Setenv("SHIPPING_KAFKA_CA_FILE", bad)
	t.Setenv("SHIPPING_KAFKA_CERT_FILE", "")
	t.Setenv("SHIPPING_KAFKA_KEY_FILE", "")
	if _, err := loadKafkaTLS(); err == nil {
		t.Fatal("accepted malformed CA")
	}
}
