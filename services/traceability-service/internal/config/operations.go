package config

import (
	"errors"
	"strconv"
	"strings"
)

type Operations struct {
	RelayEnabled, ExpiryEnabled              bool
	Brokers                                  []string
	KafkaCAFile, KafkaCertFile, KafkaKeyFile string
}

func LoadOperations(getenv func(string) string) (Operations, error) {
	result := Operations{ExpiryEnabled: true}
	for _, flag := range []struct {
		name   string
		target *bool
	}{{"OUTBOX_RELAY_ENABLED", &result.RelayEnabled}, {"EXPIRY_WORKER_ENABLED", &result.ExpiryEnabled}} {
		if value := getenv(flag.name); value != "" {
			b, err := strconv.ParseBool(value)
			if err != nil {
				return Operations{}, errors.New("worker enable flags must be booleans")
			}
			*flag.target = b
		}
	}
	if result.RelayEnabled {
		if getenv("APP_MODE") == "production" {
			result.KafkaCAFile = getenv("TRACEABILITY_KAFKA_CA_FILE")
			result.KafkaCertFile = getenv("TRACEABILITY_KAFKA_CERT_FILE")
			result.KafkaKeyFile = getenv("TRACEABILITY_KAFKA_KEY_FILE")
			if result.KafkaCAFile == "" || (result.KafkaCertFile == "") != (result.KafkaKeyFile == "") {
				return Operations{}, errors.New("production relay requires a Kafka TLS CA and a paired client certificate/key if configured")
			}
		}
		for _, broker := range strings.Split(getenv("KAFKA_BROKERS"), ",") {
			broker = strings.TrimSpace(broker)
			if broker == "" {
				return Operations{}, errors.New("enabled outbox relay requires explicit KAFKA_BROKERS")
			}
			result.Brokers = append(result.Brokers, broker)
		}
	}
	return result, nil
}
