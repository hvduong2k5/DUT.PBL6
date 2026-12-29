package inspection

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"os"
	"strings"
	"testing"
	"time"
)

// Invoked by the shared schema runner with actual Inventory SQL-backed output.
func TestInventoryExaminationProducerContract(t *testing.T) {
	raw := os.Getenv("CARE_EXAMINATION_CONTRACT_JSON")
	if raw == "" {
		t.Skip("run scripts/test-return-examination-contract.py")
	}
	_, canonical, err := DecodeExamination([]byte(raw))
	require.NoError(t, err)
	_, again, err := DecodeExamination(canonical)
	require.NoError(t, err)
	require.Equal(t, string(canonical), string(again))
}

func examinationFixture() ExaminationEvent {
	id := uuid.NewString()
	return ExaminationEvent{SpecVersion: "1.0", ID: uuid.NewString(), Source: "urn:omama:inventory-service", Type: ExaminationEventType, Subject: id, Time: time.Now().UTC(), ContentType: "application/json", CorrelationID: uuid.NewString(), Traceparent: "00-11111111111111111111111111111111-2222222222222222-01", Data: ExaminationData{InspectionID: uuid.NewString(), RequestID: uuid.NewString(), ReceiptID: uuid.NewString(), CaseID: id, DecisionID: uuid.NewString(), DecisionVersion: 1, OrderID: uuid.NewString(), ShipmentID: uuid.NewString(), WarehouseID: uuid.NewString(), ScopeHash: strings.Repeat("a", 64), Status: "RECORDED_PENDING_DISPOSITION", Disposition: "QUARANTINE", Revision: 1, Lines: []ExaminationLine{{CaseLineID: uuid.NewString(), Intact: 1}}}}
}

func TestDecodeExaminationClosedAndCanonical(t *testing.T) {
	event := examinationFixture()
	event.Data.Lines = append(event.Data.Lines, ExaminationLine{CaseLineID: uuid.NewString(), Damaged: 1})
	raw, err := json.Marshal(event)
	require.NoError(t, err)
	_, canonical, err := DecodeExamination(raw)
	require.NoError(t, err)
	event.Data.Lines[0], event.Data.Lines[1] = event.Data.Lines[1], event.Data.Lines[0]
	pretty, err := json.MarshalIndent(event, "", "  ")
	require.NoError(t, err)
	_, again, err := DecodeExamination(pretty)
	require.NoError(t, err)
	require.Equal(t, string(canonical), string(again))
	for name, alter := range map[string]func(string) string{
		"unknown":       func(s string) string { return strings.Replace(s, `"data":`, `"private_contact":"secret","data":`, 1) },
		"duplicate":     func(s string) string { return strings.Replace(s, `"revision":1`, `"revision":1,"revision":1`, 1) },
		"case alias":    func(s string) string { return strings.Replace(s, `"revision":1`, `"Revision":1`, 1) },
		"missing count": func(s string) string { return strings.Replace(s, `,"damaged_quantity":0`, "", 1) },
		"fraction":      func(s string) string { return strings.Replace(s, `"revision":1`, `"revision":1.5`, 1) },
		"overflow":      func(s string) string { return strings.Replace(s, `"revision":1`, `"revision":2147483648`, 1) },
		"null":          func(s string) string { return strings.Replace(s, `"revision":1`, `"revision":null`, 1) },
		"trailing":      func(s string) string { return s + ` {}` },
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := DecodeExamination([]byte(alter(string(raw))))
			require.ErrorIs(t, err, ErrInvalid)
		})
	}
	for name, alter := range map[string]func(*ExaminationEvent){
		"future":          func(e *ExaminationEvent) { e.Time = time.Now().Add(time.Hour) },
		"subject":         func(e *ExaminationEvent) { e.Subject = uuid.NewString() },
		"source":          func(e *ExaminationEvent) { e.Source = "untrusted" },
		"zero trace":      func(e *ExaminationEvent) { e.Traceparent = "00-00000000000000000000000000000000-2222222222222222-01" },
		"stock authority": func(e *ExaminationEvent) { e.Data.Disposition = "SELLABLE" },
		"no observation":  func(e *ExaminationEvent) { e.Data.Lines[0].Intact = 0 },
		"negative":        func(e *ExaminationEvent) { e.Data.Lines[0].Intact = -1 },
		"sum overflow":    func(e *ExaminationEvent) { e.Data.Lines[0].Intact = 2147483647; e.Data.Lines[0].Damaged = 1 },
		"invalid uuid":    func(e *ExaminationEvent) { e.Data.ReceiptID = "receipt" },
	} {
		t.Run(name, func(t *testing.T) {
			e := examinationFixture()
			alter(&e)
			raw, _ := json.Marshal(e)
			_, _, err := DecodeExamination(raw)
			require.ErrorIs(t, err, ErrInvalid)
		})
	}
}
