package broker

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hvduong2k5/DUT.PBL6/services/traceability-service/internal/domain"
	"github.com/segmentio/kafka-go"
)

type Kafka struct {
	writer    *kafka.Writer
	transport *kafka.Transport
}

// NewKafka provides the existing plaintext transport for isolated fixtures.
func NewKafka(mode string, brokers []string) (*Kafka, error) {
	if mode != "sandbox" {
		return nil, errors.New("sandbox broker endpoints required")
	}
	return newKafka(brokers, "traceability-service-sandbox", nil)
}

// NewProductionKafka verifies broker TLS and optionally supplies a client certificate.
func NewProductionKafka(brokers []string, caFile, certFile, keyFile string) (*Kafka, error) {
	ca, err := os.ReadFile(caFile)
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		return nil, errors.New("invalid Kafka TLS CA")
	}
	if (certFile == "") != (keyFile == "") {
		return nil, errors.New("Kafka client certificate and key must be configured together")
	}
	config := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}
	if certFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, errors.New("invalid Kafka client certificate or key")
		}
		config.Certificates = []tls.Certificate{cert}
	}
	return newKafka(brokers, "traceability-service", config)
}

func newKafka(brokers []string, clientID string, config *tls.Config) (*Kafka, error) {
	if len(brokers) == 0 {
		return nil, errors.New("broker endpoints required")
	}
	for _, addr := range brokers {
		host, port, err := net.SplitHostPort(addr)
		n, convert := strconv.Atoi(port)
		if err != nil || convert != nil || host == "" || n < 1 || n > 65535 || strings.ContainsAny(addr, "@/?#") {
			return nil, errors.New("invalid broker address")
		}
	}
	transport := &kafka.Transport{DialTimeout: 2 * time.Second, IdleTimeout: 10 * time.Second, ClientID: clientID, TLS: config}
	writer := &kafka.Writer{Addr: kafka.TCP(brokers...), Balancer: &kafka.Hash{}, RequiredAcks: kafka.RequireAll, Async: false, MaxAttempts: 1, BatchSize: 1, BatchTimeout: time.Millisecond, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, AllowAutoTopicCreation: false, Transport: transport}
	return &Kafka{writer: writer, transport: transport}, nil
}
func (k *Kafka) Publish(ctx context.Context, m domain.OutboxMessage) error {
	if k == nil || k.writer == nil {
		return domain.ErrUnavailable
	}
	if err := domain.ValidateEvent(m); err != nil {
		return err
	}
	return k.writer.WriteMessages(ctx, kafka.Message{Topic: m.Topic, Key: []byte(m.Key), Value: []byte(m.Payload), Headers: []kafka.Header{{Key: "ce_id", Value: []byte(m.ID)}, {Key: "ce_type", Value: []byte(m.Type)}}})
}
func (k *Kafka) Close() error {
	err := k.writer.Close()
	k.transport.CloseIdleConnections()
	return err
}
