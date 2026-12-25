package worker

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
)

// loadKafkaTLS keeps the existing plaintext listener only for unconfigured deployments.
// kafka-go verifies each broker's advertised hostname against this trust bundle.
func loadKafkaTLS() (*tls.Config, error) {
	enabled := os.Getenv("FULFILLMENT_KAFKA_TLS_ENABLED")
	ca := os.Getenv("FULFILLMENT_KAFKA_CA_FILE")
	cert, key := os.Getenv("FULFILLMENT_KAFKA_CERT_FILE"), os.Getenv("FULFILLMENT_KAFKA_KEY_FILE")
	switch enabled {
	case "", "false":
		if ca != "" || cert != "" || key != "" {
			return nil, errors.New("Kafka TLS files require FULFILLMENT_KAFKA_TLS_ENABLED=true")
		}
		return nil, nil
	case "true":
	default:
		return nil, errors.New("FULFILLMENT_KAFKA_TLS_ENABLED must be true or false")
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

type KafkaConfig struct {
	Brokers   []string
	transport *kafka.Transport
}

func LoadKafkaConfig() (KafkaConfig, error) {
	var cfg KafkaConfig
	security, err := loadKafkaTLS()
	if err != nil {
		return cfg, err
	}
	raw := os.Getenv("FULFILLMENT_KAFKA_BROKERS")
	if raw == "" && security == nil {
		return cfg, nil
	}
	for _, item := range strings.Split(raw, ",") {
		addr := strings.TrimSpace(item)
		if addr == "" {
			return KafkaConfig{}, errors.New("FULFILLMENT_KAFKA_BROKERS requires nonempty broker addresses")
		}
		cfg.Brokers = append(cfg.Brokers, addr)
	}
	if security != nil {
		cfg.transport = &kafka.Transport{TLS: security}
	}
	return cfg, nil
}

func (c KafkaConfig) CloseIdleConnections() {
	if c.transport != nil {
		c.transport.CloseIdleConnections()
	}
}

func (c KafkaConfig) Writer() *kafka.Writer {
	w := &kafka.Writer{Addr: kafka.TCP(c.Brokers...), Balancer: &kafka.Hash{}, RequiredAcks: kafka.RequireAll, WriteTimeout: 5 * time.Second}
	if c.transport != nil {
		w.Transport = c.transport
	}
	return w
}

func (c KafkaConfig) ReadyReader() *kafka.Reader {
	cfg := kafka.ReaderConfig{Brokers: c.Brokers, Topic: "order.events.v3", GroupID: "fulfillment-ready-v1", StartOffset: kafka.FirstOffset, CommitInterval: 0, MaxBytes: 1048576}
	if c.transport != nil {
		dialer := *kafka.DefaultDialer
		dialer.TLS = c.transport.TLS
		cfg.Dialer = &dialer
	}
	return kafka.NewReader(cfg)
}
