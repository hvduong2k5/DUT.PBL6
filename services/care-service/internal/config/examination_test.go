package config

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestExaminationEventsExplicitConfiguration(t *testing.T) {
	for _, v := range []struct {
		flag, brokers string
		valid         bool
	}{
		{"", "", true}, {"false", "", true}, {"true", "", false}, {"TRUE", "host:9092", false},
		{"true", "kafka:9092", true}, {"true", "127.0.0.1:9092,[::1]:9093", true},
		{"true", "kafka", false}, {"true", "kafka:0", false}, {"true", "kafka:65536", false},
		{"true", "kafka:9092,", false}, {"true", " kafka:9092", false},
		{"true", "bad host:9092", false}, {"true", "host/path:9092", false},
	} {
		err := validateExaminationEvents(v.flag, v.brokers)
		if v.valid {
			require.NoError(t, err)
		} else {
			require.Error(t, err)
		}
	}
}
