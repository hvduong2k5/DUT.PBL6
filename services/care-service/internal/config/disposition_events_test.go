package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDispositionEventsAreDefaultOffAndNeedExaminationsAndBrokers(t *testing.T) {
	t.Setenv("CARE_INTERNAL_TOKEN", strings.Repeat("g", 32))
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("CARE_RETURN_EXAMINATION_EVENTS_ENABLED", "")
	t.Setenv("CARE_RETURN_DISPOSITION_EVENTS_ENABLED", "")
	t.Setenv("KAFKA_BROKERS", "")
	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.ReturnDispositionEventsEnabled)

	t.Setenv("CARE_RETURN_DISPOSITION_EVENTS_ENABLED", "yes")
	_, err = Load()
	require.Error(t, err)
	t.Setenv("CARE_RETURN_DISPOSITION_EVENTS_ENABLED", "true")
	_, err = Load()
	require.Error(t, err, "needs examinations and brokers")
	t.Setenv("KAFKA_BROKERS", "broker:9092")
	_, err = Load()
	require.Error(t, err, "needs the examination consumer")
	t.Setenv("CARE_RETURN_EXAMINATION_EVENTS_ENABLED", "true")
	cfg, err = Load()
	require.NoError(t, err)
	require.True(t, cfg.ReturnDispositionEventsEnabled)
}

func TestDecisionEventsAreDefaultOffAndValidated(t *testing.T) {
	t.Setenv("CARE_INTERNAL_TOKEN", strings.Repeat("g", 32))
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("CARE_RETURN_DECISION_EVENTS_ENABLED", "")
	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.ReturnDecisionEventsEnabled)
	t.Setenv("CARE_RETURN_DECISION_EVENTS_ENABLED", "maybe")
	_, err = Load()
	require.Error(t, err)
	t.Setenv("CARE_RETURN_DECISION_EVENTS_ENABLED", "true")
	cfg, err = Load()
	require.NoError(t, err)
	require.True(t, cfg.ReturnDecisionEventsEnabled)
}
