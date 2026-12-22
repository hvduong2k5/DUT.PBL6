package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	careReturns "github.com/omamx/care-service/internal/returns"
)

const customerIntakeBodyLimit = 65536

func (h *ReturnHandler) CreateAdmitted(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	actor, ok := AuthenticatedActor(r.Context())
	if !ok {
		writeError(w, r, 401, "UNAUTHENTICATED", "Authentication is required", nil)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 || len(keys[0]) < 16 || len(keys[0]) > 128 || strings.IndexFunc(keys[0], func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		writeError(w, r, 400, "IDEMPOTENCY_KEY_REQUIRED", "One stable retry key is required", nil)
		return
	}
	mediaType, _, mediaErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if len(r.Header.Values("Content-Type")) != 1 || mediaErr != nil || mediaType != "application/json" {
		writeError(w, r, 415, "UNSUPPORTED_MEDIA_TYPE", "JSON is required", nil)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, customerIntakeBodyLimit))
	if err != nil {
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			writeError(w, r, 413, "REQUEST_TOO_LARGE", "Request exceeds supported size", nil)
		} else {
			writeDomainError(w, r, domain.ErrInvalidArgument)
		}
		return
	}
	request, err := parseCustomerIntake(body)
	if err != nil {
		writeDomainError(w, r, domain.ErrInvalidArgument)
		return
	}
	value, created, err := h.service.CreateAdmitted(r.Context(), careReturns.CreateInput{ActorID: actor.ID, OrderID: request.OrderID, Resolution: request.Resolution, ReasonCode: request.ReasonCode, CustomerNote: request.CustomerNote, Lines: request.Lines, EvidenceFileIDs: request.EvidenceFileIDs, RequestID: RequestID(r.Context()), IdempotencyKey: keys[0]})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"data": value})
}

func parseCustomerIntake(body []byte) (createReturnRequest, error) {
	invalid := domain.ErrInvalidArgument
	if !utf8.Valid(body) {
		return createReturnRequest{}, invalid
	}
	unique := json.NewDecoder(bytes.NewReader(body))
	unique.UseNumber()
	if err := uniqueIntakeJSON(unique, 0); err != nil {
		return createReturnRequest{}, invalid
	}
	if _, err := unique.Token(); err != io.EOF {
		return createReturnRequest{}, invalid
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || len(fields) != 6 {
		return createReturnRequest{}, invalid
	}
	var request createReturnRequest
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil {
		return createReturnRequest{}, invalid
	}
	id, err := uuid.Parse(request.OrderID)
	if err != nil || id == uuid.Nil || id.String() != request.OrderID || (request.Resolution != "RETURN_AND_REFUND" && request.Resolution != careReturns.ExchangeSameSKU) || len(request.ReasonCode) > 50 || strings.TrimSpace(request.ReasonCode) == "" || strings.ContainsRune(request.ReasonCode, 0) || len(request.CustomerNote) > 2000 || strings.ContainsRune(request.CustomerNote, 0) || request.Lines == nil || len(request.Lines) < 1 || len(request.Lines) > 50 || request.EvidenceFileIDs == nil || len(request.EvidenceFileIDs) > 6 {
		return createReturnRequest{}, invalid
	}
	// Require every field, including explicit empty note/evidence, and reject nulls.
	for _, name := range []string{"order_id", "requested_resolution", "reason_code", "customer_note", "lines", "evidence_file_ids"} {
		if len(fields[name]) == 0 || bytes.Equal(bytes.TrimSpace(fields[name]), []byte("null")) {
			return createReturnRequest{}, invalid
		}
	}
	seen := map[string]bool{}
	var rawLines []map[string]json.RawMessage
	if json.Unmarshal(fields["lines"], &rawLines) != nil {
		return createReturnRequest{}, invalid
	}
	for _, line := range rawLines {
		if len(line) != 2 || len(line["order_line_id"]) == 0 || len(line["quantity"]) == 0 || bytes.Equal(bytes.TrimSpace(line["order_line_id"]), []byte("null")) || bytes.Equal(bytes.TrimSpace(line["quantity"]), []byte("null")) {
			return createReturnRequest{}, invalid
		}
	}
	for _, line := range request.Lines {
		if strings.TrimSpace(line.OrderLineID) == "" || len(line.OrderLineID) > 100 || strings.ContainsRune(line.OrderLineID, 0) || seen[line.OrderLineID] || line.Quantity < 1 || line.Quantity > 2147483647 {
			return createReturnRequest{}, invalid
		}
		seen[line.OrderLineID] = true
	}
	var files []string
	if json.Unmarshal(fields["evidence_file_ids"], &files) != nil {
		return createReturnRequest{}, invalid
	}
	seen = map[string]bool{}
	for _, file := range files {
		id, err := uuid.Parse(file)
		if err != nil || id == uuid.Nil || id.String() != file || seen[file] {
			return createReturnRequest{}, invalid
		}
		seen[file] = true
	}
	return request, nil
}

// Bounded-depth token walk rejects duplicate object names, including escaped keys.
func uniqueIntakeJSON(decoder *json.Decoder, depth int) error {
	if depth > 8 {
		return domain.ErrInvalidArgument
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || seen[name] {
				return domain.ErrInvalidArgument
			}
			seen[name] = true
			if err := uniqueIntakeJSON(decoder, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := uniqueIntakeJSON(decoder, depth+1); err != nil {
				return err
			}
		}
	default:
		return domain.ErrInvalidArgument
	}
	_, err = decoder.Token()
	return err
}
