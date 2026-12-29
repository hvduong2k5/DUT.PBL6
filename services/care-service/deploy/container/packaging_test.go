package container

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCareContainerPackagingConvention(t *testing.T) {
	root := filepath.Join("..", "..")
	files, err := filepath.Glob(filepath.Join(root, "Dockerfile*"))
	require.NoError(t, err)
	require.Len(t, files, 2)
	_, err = os.Stat(filepath.Join(root, "docker-compose.yml"))
	require.True(t, os.IsNotExist(err), "service-local application Compose is not supported")
	for _, name := range []string{"Dockerfile", "Dockerfile.coolify"} {
		body, err := os.ReadFile(filepath.Join(root, name))
		require.NoError(t, err)
		text := string(body)
		for _, tool := range []string{"care-service", "care-migrate", "care-return-intake-status"} {
			require.Contains(t, text, "/app/"+tool)
		}
		require.Contains(t, text, "USER appuser:appgroup")
		require.Contains(t, text, `ENTRYPOINT ["/app/care-service"]`)
		require.Contains(t, text, "${HTTP_PORT:-8006}")
		require.NotContains(t, text, "COPY . .", "only explicit source/artifact directories enter the image")
		require.NotContains(t, text, "ENV SCANNER_MODE")
		require.NotContains(t, text, "ENV CARE_RETURN_ADMISSIONS_ENABLED")
		if name == "Dockerfile" {
			require.NotContains(t, text, "go build")
			require.Contains(t, text, "bin/linux-${TARGETARCH}")
		} else {
			require.Contains(t, text, "FROM golang:1.27.3-bookworm AS builder")
			require.Contains(t, text, "ENV ENVIRONMENT=production")
			require.Contains(t, text, "GOTOOLCHAIN=local")
			require.Contains(t, text, "GOARCH=${TARGETARCH}")
			require.Contains(t, text, "./cmd/return-intake-status")
		}
	}
	body, err := os.ReadFile(filepath.Join(root, ".dockerignore"))
	require.NoError(t, err)
	for _, rule := range []string{".git", ".env", ".env.*", "**/.env.*", "*.key", "*.pem", ".tmp/", "!bin/linux-amd64/", "!bin/linux-arm64/"} {
		require.Contains(t, strings.Fields(string(body)), rule)
	}
}

// Opt-in local images only: never pulls or contacts application dependencies.
func TestPackagedRuntimeTools(t *testing.T) {
	image := os.Getenv("CARE_CONTAINER_TEST_IMAGE")
	if image == "" {
		t.Skip("set CARE_CONTAINER_TEST_IMAGE to a locally built disposable image")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "docker", "run", "--rm", "--pull=never", "--network=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--entrypoint=/bin/sh", image, "-ec", `
test "$(id -u)" = 10001
test "$(find /app -maxdepth 1 -type f | wc -l)" -eq 3
for binary in care-service care-migrate care-return-intake-status; do test -x "/app/$binary"; done
set +e
output=$(/app/care-return-intake-status --limit 0 2>&1)
result=$?
set -e
test "$result" = 1
case "$output" in *"invalid arguments"*) ;; *) exit 1 ;; esac
set +e
output=$(/app/care-migrate 2>&1)
result=$?
set -e
test "$result" = 1
case "$output" in *"DATABASE_URL is required"*) ;; *) exit 1 ;; esac
if test "${ENVIRONMENT:-}" = production; then
    set +e
    output=$(/app/care-service 2>&1)
    result=$?
    set -e
    test "$result" = 1
    case "$output" in *"SCANNER_MODE=noop is forbidden in production"*) ;; *) exit 1 ;; esac
fi
`)
	output, err := command.CombinedOutput()
	require.NoError(t, err, "packaged tools: %s", output)
}
