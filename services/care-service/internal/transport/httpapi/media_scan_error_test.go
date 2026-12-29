package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestMediaScanErrorContract(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrMediaUnsafe, 422, "MEDIA_UNSAFE"},
		{domain.ErrMediaScanUnavailable, 503, "MEDIA_SCAN_UNAVAILABLE"},
		{domain.ErrDependencyUnavailable, 503, "DEPENDENCY_UNAVAILABLE"},
	} {
		w := httptest.NewRecorder()
		writeDomainError(w, httptest.NewRequest("POST", "/", nil), tc.err)
		require.Equal(t, tc.status, w.Code)
		var body errorEnvelope
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Equal(t, tc.code, body.Error.Code)
		require.NotEmpty(t, body.Error.Message)
	}
}
