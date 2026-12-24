package reviews

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestReviewValidation(t *testing.T) {
	ctx := context.Background()
	author := Author{uuid.New(), true}
	input := Submission{OrderID: uuid.New(), LineID: uuid.New(), Stars: 5}
	key := uuid.NewString()
	service := Service{}
	for _, stars := range []int{0, -1, 6} {
		invalid := input
		invalid.Stars = stars
		_, err := service.Create(ctx, author, key, invalid)
		require.ErrorIs(t, err, domain.ErrInvalidArgument)
	}
	for _, message := range []string{"Liên hệ 090 123 4567", "mua tại https://example.org", "qa@example.org", "x\x00", strings.Repeat("ế", 1001)} {
		input.Comment = message
		_, err := service.Create(ctx, author, key, input)
		require.ErrorIs(t, err, domain.ErrInvalidArgument)
	}
	require.True(t, ValidText(strings.Repeat("ế", 1000)))
	require.True(t, ValidText("Mè đen hơi đắng, hợp gu mình!"))
	input.Comment = ""
	_, err := service.Create(ctx, author, key, input)
	require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	author.CanReview = false
	_, err = service.Create(ctx, author, key, input)
	require.ErrorIs(t, err, domain.ErrForbidden)
	staff := Staff{Principal: uuid.New(), CanReplyGlobal: true}
	change := Change{ID: uuid.New(), Version: 1, Action: Hide, Text: "Nội dung"}
	_, err = service.Respond(ctx, staff, key, change)
	require.ErrorIs(t, err, domain.ErrForbidden)
	staff.CanModerateGlobal = true
	change.Text = "  "
	_, err = service.Respond(ctx, staff, key, change)
	require.ErrorIs(t, err, domain.ErrInvalidArgument)
	staff.CanReplyGlobal = false
	change.Action = Reply
	change.Text = "Cảm ơn bạn"
	_, err = service.Respond(ctx, staff, key, change)
	require.ErrorIs(t, err, domain.ErrForbidden)
}

func TestReviewRejectsAmbiguousEvidence(t *testing.T) {
	line := `{"order_line_id":"` + uuid.NewString() + `","sku_code":"MX-01"}`
	for _, response := range []string{`{}`, `{"lines":null}`, `{"lines":[]}{ }`, `{"lines":[{}]}`, `{"lines":[` + line + "," + line + `]}`, strings.Repeat(" ", 33000) + `{"lines":[]}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(response)) }))
		client, err := NewOrderClient(srv.URL, strings.Repeat("x", 32))
		require.NoError(t, err)
		_, err = client.DeliveredLines(context.Background(), uuid.New(), uuid.New())
		srv.Close()
		require.ErrorIs(t, err, domain.ErrDependencyUnavailable)
	}
}
