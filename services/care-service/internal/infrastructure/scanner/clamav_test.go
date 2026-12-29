package scanner

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

type memoryCandidate []byte

func (m memoryCandidate) OpenVerifiedCandidate(context.Context, string, domain.StoredObject) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(m)), nil
}
func scanObject(data []byte) domain.StoredObject {
	hash := sha256.Sum256(data)
	return domain.StoredObject{Size: int64(len(data)), ETag: "verified-etag", ChecksumSHA256: hex.EncodeToString(hash[:])}
}

// This is a protocol double, not a malware engine. Real-engine smoke is separate.
func daemonDouble(t *testing.T, reply string) (string, <-chan []byte) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	captured := make(chan []byte, 8)
	var wait sync.WaitGroup
	wait.Add(1)
	go func() {
		defer wait.Done()
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			wait.Add(1)
			go func() {
				defer wait.Done()
				defer connection.Close()
				_ = connection.SetDeadline(time.Now().Add(3 * time.Second))
				reader := bufio.NewReader(connection)
				command, err := reader.ReadString(0)
				if err != nil {
					return
				}
				switch command {
				case "zPING\x00":
					_, _ = io.WriteString(connection, "PONG\x00")
				case "zVERSIONCOMMANDS\x00":
					_, _ = io.WriteString(connection, "ClamAV test/1/test | COMMANDS: PING VERSIONCOMMANDS INSTREAM\x00")
				case "zINSTREAM\x00":
					var data bytes.Buffer
					for {
						var length uint32
						if binary.Read(reader, binary.BigEndian, &length) != nil {
							return
						}
						if length == 0 {
							break
						}
						if length > 32<<10 {
							return
						}
						if _, err = io.CopyN(&data, reader, int64(length)); err != nil {
							return
						}
					}
					captured <- data.Bytes()
					if reply == "STALL" {
						_, _ = io.Copy(io.Discard, connection)
						return
					}
					_, _ = io.WriteString(connection, reply)
				}
			}()
		}
	}()
	t.Cleanup(func() { _ = listener.Close(); wait.Wait() })
	return listener.Addr().String(), captured
}

func TestClamAVStreamsExactVerifiedBytes(t *testing.T) {
	data := bytes.Repeat([]byte("verified bytes"), 10000)
	address, captured := daemonDouble(t, "stream: OK\x00")
	scanner, err := NewClamAV(ClamAVConfig{Network: "tcp", Address: address, AllowInsecureTCP: true, Timeout: time.Second}, memoryCandidate(data))
	require.NoError(t, err)
	require.NoError(t, scanner.Health(context.Background()))
	require.NoError(t, scanner.Scan(context.Background(), "care/verified-candidates/"+uuid.NewString(), scanObject(data)))
	require.Equal(t, data, <-captured)
}

func TestClamAVRejectsNonCleanOrAmbiguousResults(t *testing.T) {
	for _, reply := range []string{"stream: Test-Signature FOUND\x00", "stream:  FOUND\x00", "stream: OK\nstream: Test FOUND\x00", "stream: secret ERROR\x00", "OK\x00", "stream: OK\n", "stream: OK\x00stream: Bad FOUND\x00", strings.Repeat("x", 4097), "", "STALL"} {
		t.Run(strings.ReplaceAll(reply[:min(len(reply), 30)], "\x00", "_"), func(t *testing.T) {
			address, _ := daemonDouble(t, reply)
			client, err := NewClamAV(ClamAVConfig{Network: "tcp", Address: address, AllowInsecureTCP: true, Timeout: time.Second}, memoryCandidate("proof"))
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			err = client.Scan(ctx, "care/verified-candidates/"+uuid.NewString(), scanObject([]byte("proof")))
			if reply == "stream: Test-Signature FOUND\x00" {
				require.ErrorIs(t, err, domain.ErrMediaUnsafe)
			} else {
				require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
			}
			require.NotContains(t, err.Error(), "secret")
			require.NotContains(t, err.Error(), "Signature")
		})
	}
}

func TestClamAVRejectsChangedOrInvalidSnapshots(t *testing.T) {
	address, _ := daemonDouble(t, "stream: OK\x00")
	for _, data := range []string{"proo", "proof-extra", "other"} {
		client, err := NewClamAV(ClamAVConfig{Network: "tcp", Address: address, AllowInsecureTCP: true, Timeout: time.Second}, memoryCandidate(data))
		require.NoError(t, err)
		err = client.Scan(context.Background(), "care/verified-candidates/"+uuid.NewString(), scanObject([]byte("proof")))
		require.ErrorIs(t, err, domain.ErrMediaPolicy)
	}
	client, err := NewClamAV(ClamAVConfig{Network: "tcp", Address: address, AllowInsecureTCP: true, Timeout: time.Second}, memoryCandidate("proof"))
	require.NoError(t, err)
	for _, key := range []string{"source", "care/verified-candidates/../source", "https://private.invalid/object"} {
		require.ErrorIs(t, client.Scan(context.Background(), key, scanObject([]byte("proof"))), domain.ErrMediaPolicy)
	}
	object := scanObject([]byte("proof"))
	object.Size = MaxScanBytes + 1
	require.ErrorIs(t, client.Scan(context.Background(), "care/verified-candidates/"+uuid.NewString(), object), domain.ErrMediaPolicy)
}

func TestClamAVConfigurationAndUnavailableHealth(t *testing.T) {
	for _, cfg := range []ClamAVConfig{{}, {Network: "unix", Address: "relative", Timeout: time.Second}, {Network: "tcp", Address: "127.0.0.1:3310", Timeout: time.Second}, {Network: "tcp", Address: "https://host:3310", AllowInsecureTCP: true, Timeout: time.Second}, {Network: "tcp", Address: "host:0", AllowInsecureTCP: true, Timeout: time.Second}} {
		require.Error(t, cfg.Validate())
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	listener.Close()
	client, err := NewClamAV(ClamAVConfig{Network: "tcp", Address: address, AllowInsecureTCP: true, Timeout: time.Second}, memoryCandidate("proof"))
	require.NoError(t, err)
	require.ErrorIs(t, client.Health(context.Background()), domain.ErrDependencyUnavailable)
}

func TestClamAVQueuedScanHonorsCancellation(t *testing.T) {
	client, err := NewClamAV(ClamAVConfig{Network: "tcp", Address: "127.0.0.1:1", AllowInsecureTCP: true, Timeout: time.Second}, memoryCandidate("proof"))
	require.NoError(t, err)
	for range cap(client.slots) {
		client.slots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, client.Scan(ctx, "care/verified-candidates/"+uuid.NewString(), scanObject([]byte("proof"))), domain.ErrDependencyUnavailable)
	require.Equal(t, 4, len(client.slots))
}

// Use only an isolated daemon with the documented harmless custom signature.
// This does NOT verify official databases, freshness or production scan limits.
func TestClamAVRealDaemon(t *testing.T) {
	address := os.Getenv("CARE_CLAMAV_TEST_ADDRESS")
	if address == "" {
		t.Skip("set CARE_CLAMAV_TEST_ADDRESS for an isolated clamd smoke test")
	}
	host, _, err := net.SplitHostPort(address)
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1", host)
	for _, data := range []string{"care-clean-smoke", "care-clamav-isolated-smoke"} {
		client, err := NewClamAV(ClamAVConfig{Network: "tcp", Address: address, AllowInsecureTCP: true, Timeout: 5 * time.Second}, memoryCandidate(data))
		require.NoError(t, err)
		require.NoError(t, client.Health(context.Background()))
		err = client.Scan(context.Background(), "care/verified-candidates/"+uuid.NewString(), scanObject([]byte(data)))
		if data == "care-clean-smoke" {
			require.NoError(t, err)
		} else {
			require.True(t, errors.Is(err, domain.ErrMediaUnsafe), "test signature must be detected")
		}
	}
}

func TestFreshVersion(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	const prefix = "ClamAV 1.5.4/28212/"
	require.True(t, freshVersion(prefix+now.Add(-72*time.Hour).Format(time.ANSIC), now, 72*time.Hour))
	for _, reply := range []string{"ClamAV 1.5.4", prefix + "invalid", prefix + now.Add(-73*time.Hour).Format(time.ANSIC), prefix + now.Add(time.Hour).Format(time.ANSIC), "ClamAV 1.5.4/0/" + now.Format(time.ANSIC)} {
		require.False(t, freshVersion(reply, now, 72*time.Hour))
	}
}

func TestMissingSignatureMetadataFailsClosed(t *testing.T) {
	addr, received := daemonDouble(t, "stream: OK\x00")
	client, err := NewClamAV(ClamAVConfig{Network: "tcp", Address: addr, AllowInsecureTCP: true, Timeout: time.Second, MaxSignatureAge: 72 * time.Hour}, memoryCandidate("proof"))
	require.NoError(t, err)
	require.ErrorIs(t, client.Health(context.Background()), domain.ErrDependencyUnavailable)
	require.ErrorIs(t, client.Scan(context.Background(), "care/verified-candidates/"+uuid.NewString(), scanObject([]byte("proof"))), domain.ErrDependencyUnavailable)
	require.Empty(t, received)
}
