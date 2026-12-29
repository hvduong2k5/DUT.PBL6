package ci

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

type workflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		Uses     string            `yaml:"uses"`
		RunsOn   string            `yaml:"runs-on"`
		Timeout  int               `yaml:"timeout-minutes"`
		Env      map[string]string `yaml:"env"`
		Services map[string]struct {
			Image   string            `yaml:"image"`
			Env     map[string]string `yaml:"env"`
			Ports   []string          `yaml:"ports"`
			Options string            `yaml:"options"`
		} `yaml:"services"`
		Steps []struct {
			Uses      string            `yaml:"uses"`
			Directory string            `yaml:"working-directory"`
			Env       map[string]string `yaml:"env"`
			With      map[string]string `yaml:"with"`
			Run       string            `yaml:"run"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

func readWorkflow(t *testing.T, name string) workflow {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "..", "..", ".github", "workflows", name))
	require.NoError(t, err)
	var value workflow
	require.NoError(t, yaml.Unmarshal(content, &value))
	return value
}

func TestCareGateIsReusableAndMandatoryOnDev(t *testing.T) {
	care := readWorkflow(t, "care-service.yml")
	for _, trigger := range []string{"workflow_call", "workflow_dispatch", "pull_request", "push"} {
		require.Contains(t, care.On, trigger)
	}
	for _, trigger := range []string{"pull_request", "push"} {
		config, ok := care.On[trigger].(map[string]interface{})
		require.True(t, ok)
		paths, ok := config["paths"].([]interface{})
		require.True(t, ok)
		require.Contains(t, paths, "services/care-service/**")
		require.Contains(t, paths, "services/order-service/**")
		require.Contains(t, paths, ".github/workflows/care-service.yml")
	}
	require.Equal(t, map[string]string{"contents": "read"}, care.Permissions)
	dev := readWorkflow(t, "dev-gate.yml")
	push, ok := dev.On["push"].(map[string]interface{})
	require.True(t, ok)
	require.NotContains(t, push, "paths", "authoritative Dev Gate must not be path-filtered")
	require.Equal(t, "./.github/workflows/care-service.yml", dev.Jobs["care"].Uses)
	require.Len(t, care.Jobs, 1)
	job := care.Jobs["care"]
	require.Equal(t, "ubuntu-latest", job.RunsOn)
	require.GreaterOrEqual(t, job.Timeout, 10)
	require.LessOrEqual(t, job.Timeout, 30)
	require.Equal(t, "1", job.Env["CGO_ENABLED"])
	require.Contains(t, strings.Fields(job.Env["GOFLAGS"]), "-race")
	pg := job.Services["postgres"]
	require.Equal(t, "postgres:16-alpine", pg.Image)
	require.Contains(t, pg.Options, "pg_isready")
	require.Contains(t, pg.Ports, "5432:5432")
	for _, key := range []string{"CARE_TEST_DATABASE_URL", "ORDER_CORE_TEST_DATABASE"} {
		target, err := url.Parse(job.Env[key])
		require.NoError(t, err)
		require.Equal(t, "postgres", target.Scheme)
		require.Equal(t, "127.0.0.1:5432", target.Host)
		require.Equal(t, pg.Env["POSTGRES_USER"], target.User.Username())
		password, _ := target.User.Password()
		require.Equal(t, pg.Env["POSTGRES_PASSWORD"], password)
		require.Equal(t, "/"+pg.Env["POSTGRES_DB"], target.Path)
	}
	var suite, bridge, setup, realScanner, images, inspectionBridge bool
	for _, step := range job.Steps {
		if step.Directory == "services/inventory-service" {
			inspectionBridge = true
			require.Equal(t, "true", step.Env["INVENTORY_CARE_CONTRACT_TEST"])
			require.Contains(t, step.Run, "./internal/returninspection ./migrations")
			require.Contains(t, step.Run, "go build ./...")
		}
		require.NotContains(t, step.Env, "GOFLAGS", "steps must inherit the race setting")
		require.NotContains(t, step.Env, "CGO_ENABLED", "steps must inherit the CGO setting")
		if step.Uses == "actions/setup-go@v5" {
			setup = true
			require.NotEmpty(t, step.With["go-version"])
			require.Contains(t, step.With["cache-dependency-path"], "services/care-service/go.sum")
			require.Contains(t, step.With["cache-dependency-path"], "services/order-service/go.sum")
		}
		if step.Directory == "services/care-service" && step.Env["CARE_CLAMAV_TEST_ADDRESS"] == "" {
			suite = true
			require.Equal(t, "127.0.0.1:19092", step.Env["CARE_TEST_KAFKA_BROKERS"], "the real examination consumer regression must not silently skip")
			require.Contains(t, step.Run, "go test -count=1 -timeout=180s ./...")
			require.Contains(t, step.Run, "go vet ./...")
			require.Contains(t, step.Run, "go build ./...")
		}
		if step.Env["CARE_CLAMAV_TEST_ADDRESS"] != "" {
			realScanner = true
			require.Equal(t, "127.0.0.1:3310", step.Env["CARE_CLAMAV_TEST_ADDRESS"])
			require.Contains(t, step.Run, "TestClamAVRealDaemon")
		}
		if strings.Contains(step.Run, "Dockerfile.coolify") {
			images = true
			require.Contains(t, step.Run, "-t care-ci:source services/care-service")
			require.Contains(t, step.Run, "-t care-ci:artifacts services/care-service")
			require.Contains(t, step.Run, "CARE_CONTAINER_TEST_IMAGE=care-ci:source")
			require.Contains(t, step.Run, "CARE_CONTAINER_TEST_IMAGE=care-ci:artifacts")
			require.Contains(t, step.Run, "./cmd/return-intake-status")
			require.Contains(t, step.Run, "TestPackagedRuntimeTools")
		}
		if step.Directory == "services/order-service" {
			require.Contains(t, step.Run, "./internal/careprovider ./internal/persistence")
			require.Contains(t, step.Run, "TestCareCancellation|TestCancellation")
			require.Contains(t, step.Run, "./internal/persistence ./internal/app -run 'Refund'")
			bridge = true
			require.Equal(t, "true", step.Env["ORDER_CARE_CONSUMER_CONTRACT_TEST"])
			require.Contains(t, step.Run, "TestCareReturnContextWithPostgresAndEncryptedProofs")
			require.Contains(t, step.Run, "-timeout=240s", "two-process admission/cancellation contract needs a bounded shared budget")
			require.Contains(t, step.Run, "-count=1")
		}
	}
	require.True(t, setup)
	require.True(t, suite)
	require.True(t, bridge)
	require.True(t, realScanner)
	require.True(t, images)
	require.True(t, inspectionBridge)
}
