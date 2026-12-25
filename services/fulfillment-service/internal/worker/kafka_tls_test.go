package worker

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net/http/httptest"
	"os"
	"testing"
)

func TestKafkaTLSConfiguration(t *testing.T) {
	for _, suffix := range []string{"TLS_ENABLED", "CA_FILE", "CERT_FILE", "KEY_FILE"} {
		t.Setenv("FULFILLMENT_KAFKA_"+suffix, "")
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
		t.Setenv("FULFILLMENT_KAFKA_TLS_ENABLED", tc.enabled)
		t.Setenv("FULFILLMENT_KAFKA_CA_FILE", tc.ca)
		t.Setenv("FULFILLMENT_KAFKA_CERT_FILE", tc.cert)
		t.Setenv("FULFILLMENT_KAFKA_KEY_FILE", tc.key)
		if _, err := loadKafkaTLS(); err == nil {
			t.Errorf("accepted invalid configuration: %v", tc)
		}
	}
	bad := t.TempDir() + "/ca.pem"
	if err := os.WriteFile(bad, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FULFILLMENT_KAFKA_TLS_ENABLED", "true")
	t.Setenv("FULFILLMENT_KAFKA_CA_FILE", bad)
	t.Setenv("FULFILLMENT_KAFKA_CERT_FILE", "")
	t.Setenv("FULFILLMENT_KAFKA_KEY_FILE", "")
	if _, err := loadKafkaTLS(); err == nil {
		t.Fatal("accepted malformed CA")
	}
}

// Use an unrelated key with a valid certificate so failure cannot come from CA parsing.
func TestKafkaTLSMismatchedClientKey(t *testing.T) {
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	dir := t.TempDir()
	cert := dir + "/certificate.pem"
	if err := os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	key := dir + "/key.pem"
	if err = os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FULFILLMENT_KAFKA_TLS_ENABLED", "true")
	t.Setenv("FULFILLMENT_KAFKA_CA_FILE", cert)
	t.Setenv("FULFILLMENT_KAFKA_CERT_FILE", "")
	t.Setenv("FULFILLMENT_KAFKA_KEY_FILE", "")
	if cfg, err := loadKafkaTLS(); err != nil || cfg == nil {
		t.Fatal("valid trust bundle rejected", err)
	}
	for _, bad := range []string{"", "  ", "localhost:9095, "} {
		t.Setenv("FULFILLMENT_KAFKA_BROKERS", bad)
		if _, err := LoadKafkaConfig(); err == nil {
			t.Fatal("accepted missing broker")
		}
	}
	t.Setenv("FULFILLMENT_KAFKA_CERT_FILE", cert)
	t.Setenv("FULFILLMENT_KAFKA_KEY_FILE", key)
	if _, err := loadKafkaTLS(); err == nil {
		t.Fatal("unrelated client key accepted")
	}
}
