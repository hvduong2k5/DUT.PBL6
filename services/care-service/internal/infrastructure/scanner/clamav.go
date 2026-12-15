package scanner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
)

const MaxScanBytes int64 = 100 << 20

type CandidateReader interface {
	OpenVerifiedCandidate(context.Context, string, domain.StoredObject) (io.ReadCloser, error)
}

type ClamAVConfig struct {
	Network          string
	Address          string
	AllowInsecureTCP bool
	Timeout          time.Duration
	MaxSignatureAge  time.Duration
}

func (c ClamAVConfig) Validate() error {
	if c.MaxSignatureAge < 0 {
		return errors.New("ClamAV signature age cannot be negative")
	}
	if c.Timeout < time.Second || c.Timeout > 90*time.Second {
		return errors.New("ClamAV timeout must be between 1s and 90s")
	}
	if c.Network == "unix" {
		if !strings.HasPrefix(c.Address, "/") || path.Clean(c.Address) != c.Address || strings.ContainsAny(c.Address, "\x00\r\n") {
			return errors.New("ClamAV requires an absolute Unix socket path")
		}
	} else if c.Network == "tcp" {
		host, port, err := net.SplitHostPort(c.Address)
		number, portErr := strconv.Atoi(port)
		if !c.AllowInsecureTCP || err != nil || host == "" || portErr != nil || number < 1 || number > 65535 || strings.ContainsAny(host, "/@?\x00\r\n") {
			return errors.New("ClamAV TCP requires a private host:port and explicit insecure-transport opt-in")
		}
	} else {
		return errors.New("ClamAV network must be unix or tcp")
	}
	return nil
}

type ClamAV struct {
	config ClamAVConfig
	source CandidateReader
	slots  chan struct{}
}

func NewClamAV(config ClamAVConfig, source CandidateReader) (*ClamAV, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	if source == nil {
		return nil, errors.New("verified candidate reader is required")
	}
	return &ClamAV{config: config, source: source, slots: make(chan struct{}, 4)}, nil
}

func (s *ClamAV) dial(ctx context.Context) (net.Conn, func(), error) {
	connection, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, s.config.Network, s.config.Address)
	if err != nil {
		return nil, func() {}, domain.ErrDependencyUnavailable
	}
	deadline, _ := ctx.Deadline()
	if connection.SetDeadline(deadline) != nil {
		connection.Close()
		return nil, func() {}, domain.ErrDependencyUnavailable
	}
	stop := context.AfterFunc(ctx, func() { _ = connection.Close() })
	return connection, func() { stop(); _ = connection.Close() }, nil
}

func readClamdReply(connection net.Conn) (string, error) {
	data, err := io.ReadAll(io.LimitReader(connection, 4097))
	if err != nil || len(data) == 0 || len(data) > 4096 || data[len(data)-1] != 0 || strings.Count(string(data), "\x00") != 1 {
		return "", domain.ErrDependencyUnavailable
	}
	return string(data[:len(data)-1]), nil
}

// clamd reports the loaded daily database timestamp in daemon local time.
// Production daemons must use UTC. A version string cannot attest signature origin.
func freshVersion(reply string, now time.Time, limit time.Duration) bool {
	parts := strings.Split(reply, "/")
	if len(parts) != 3 || !strings.HasPrefix(parts[0], "ClamAV ") || strings.TrimSpace(strings.TrimPrefix(parts[0], "ClamAV ")) == "" {
		return false
	}
	version, err := strconv.ParseUint(parts[1], 10, 64)
	if err != nil || version == 0 {
		return false
	}
	stamp, err := time.Parse(time.ANSIC, parts[2])
	return err == nil && !stamp.After(now) && now.Sub(stamp) <= limit
}

func (s *ClamAV) checkSignatures(ctx context.Context) error {
	if s.config.MaxSignatureAge == 0 {
		return nil
	}
	conn, done, err := s.dial(ctx)
	if err != nil {
		return err
	}
	defer done()
	if _, err = io.WriteString(conn, "zVERSION\x00"); err != nil {
		return domain.ErrDependencyUnavailable
	}
	reply, err := readClamdReply(conn)
	if err != nil || !freshVersion(reply, time.Now(), s.config.MaxSignatureAge) {
		return domain.ErrDependencyUnavailable
	}
	return nil
}

func (s *ClamAV) Health(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, s.config.Timeout)
	defer cancel()
	for _, command := range []string{"PING", "VERSIONCOMMANDS"} {
		connection, closeConn, err := s.dial(ctx)
		if err != nil {
			return err
		}
		_, err = io.WriteString(connection, "z"+command+"\x00")
		reply := ""
		if err == nil {
			reply, err = readClamdReply(connection)
		}
		closeConn()
		if err != nil {
			return domain.ErrDependencyUnavailable
		}
		if command == "PING" && reply != "PONG" {
			return domain.ErrDependencyUnavailable
		}
		if command == "VERSIONCOMMANDS" {
			_, commands, ok := strings.Cut(reply, "COMMANDS:")
			supported := false
			for _, name := range strings.Fields(commands) {
				if name == "INSTREAM" {
					supported = true
				}
			}
			if !ok || !strings.HasPrefix(reply, "ClamAV ") || !supported {
				return domain.ErrDependencyUnavailable
			}
		}
	}
	return s.checkSignatures(ctx)
}

// Only a single, well-formed INSTREAM detection is conclusive.
var detectedStream = regexp.MustCompile("^stream: [!-~]+ FOUND$")

// Scan submits only actual bytes from the exact verified candidate. Only one
// complete, unambiguous clean response AND matching byte size/SHA-256 may pass.
// No path, object URL, key, credentials or raw daemon response is sent/logged.
func (s *ClamAV) Scan(ctx context.Context, key string, expected domain.StoredObject) error {
	const prefix = "care/verified-candidates/"
	id, err := uuid.Parse(strings.TrimPrefix(key, prefix))
	digest, hashErr := hex.DecodeString(expected.ChecksumSHA256)
	if !strings.HasPrefix(key, prefix) || id == uuid.Nil || key != prefix+id.String() || err != nil || expected.Size < 1 || expected.Size > MaxScanBytes || hashErr != nil || len(digest) != sha256.Size || expected.ETag == "" {
		return domain.ErrMediaPolicy
	}
	ctx, cancel := context.WithTimeout(ctx, s.config.Timeout)
	defer cancel()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return domain.ErrDependencyUnavailable
	}
	if err := s.checkSignatures(ctx); err != nil {
		return err
	}
	connection, closeConn, err := s.dial(ctx)
	if err != nil {
		return err
	}
	defer closeConn()
	reader, err := s.source.OpenVerifiedCandidate(ctx, key, expected)
	if err != nil || reader == nil {
		return domain.ErrDependencyUnavailable
	}
	defer reader.Close()
	stop := context.AfterFunc(ctx, func() { _ = reader.Close() })
	defer stop()
	if _, err = io.WriteString(connection, "zINSTREAM\x00"); err != nil {
		return domain.ErrDependencyUnavailable
	}
	hash := sha256.New()
	total := int64(0)
	limited := io.LimitReader(reader, expected.Size+1)
	buffer := make([]byte, 32<<10)
	for {
		n, readErr := limited.Read(buffer)
		if n > 0 {
			total += int64(n)
			if total > expected.Size {
				return domain.ErrMediaPolicy
			}
			_, _ = hash.Write(buffer[:n])
			var length [4]byte
			binary.BigEndian.PutUint32(length[:], uint32(n))
			if _, err = connection.Write(length[:]); err != nil {
				return domain.ErrDependencyUnavailable
			}
			if _, err = io.Copy(connection, bytes.NewReader(buffer[:n])); err != nil {
				return domain.ErrDependencyUnavailable
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil || ctx.Err() != nil {
			return domain.ErrDependencyUnavailable
		}
	}
	if total != expected.Size || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected.ChecksumSHA256) {
		return domain.ErrMediaPolicy
	}
	if _, err = connection.Write([]byte{0, 0, 0, 0}); err != nil {
		return domain.ErrDependencyUnavailable
	}
	reply, err := readClamdReply(connection)
	if err == nil && detectedStream.MatchString(reply) {
		return domain.ErrMediaUnsafe
	}
	if err != nil || reply != "stream: OK" {
		return domain.ErrDependencyUnavailable
	}
	return nil
}
