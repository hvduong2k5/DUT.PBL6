package config

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"os"
)

// loadKafkaTLS keeps the existing plaintext listener only for unconfigured deployments.
// kafka-go verifies each broker's advertised hostname against this trust bundle.
func loadKafkaTLS() (*tls.Config, error) {
	enabled := os.Getenv("SHIPPING_KAFKA_TLS_ENABLED")
	ca := os.Getenv("SHIPPING_KAFKA_CA_FILE")
	cert, key := os.Getenv("SHIPPING_KAFKA_CERT_FILE"), os.Getenv("SHIPPING_KAFKA_KEY_FILE")
	switch enabled {
	case "", "false":
		if ca != "" || cert != "" || key != "" {
			return nil, errors.New("Kafka TLS files require SHIPPING_KAFKA_TLS_ENABLED=true")
		}
		return nil, nil
	case "true":
	default:
		return nil, errors.New("SHIPPING_KAFKA_TLS_ENABLED must be true or false")
	}
	if ca == "" || (cert == "") != (key == "") {
		return nil, errors.New("Kafka TLS requires a CA and optional paired client certificate and key")
	}
	data, err := os.ReadFile(ca)
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(data) {
		return nil, errors.New("invalid Kafka TLS CA")
	}
	config := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}
	if cert != "" {
		pair, err := tls.LoadX509KeyPair(cert, key)
		if err != nil {
			return nil, errors.New("invalid Kafka TLS client certificate or key")
		}
		config.Certificates = []tls.Certificate{pair}
	}
	return config, nil
}
