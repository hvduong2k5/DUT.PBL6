package returns

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/domain"
	"github.com/omamx/care-service/internal/shipping"
)

func TestReverseShipmentIsReadOnlyAndCaseBound(t *testing.T) {
	id := uuid.New()
	ref := uuid.NewString()
	value := Case{ID: id, OrderID: "order-1", Status: domain.ReturnCaseInFulfillment, Version: 4, ReverseShipmentID: ref, Decision: &Decision{Version: 3, Outcome: domain.ReturnCaseApproved, ReturnRequired: true, ReasonCode: "DAMAGED"}}
	repo := &fakeRepository{value: value}
	before := repo.value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(shipping.ReturnShipment{ID: ref, ReturnCaseID: id.String(), OrderID: value.OrderID, PackageID: "return-package:" + id.String(), ReasonCode: "DAMAGED", Status: "CREATED", CarrierCode: "FAKE", ServiceCode: "STANDARD", FeePayer: "SHOP", Revision: 2})
	}))
	defer srv.Close()
	client, _ := shipping.NewClient(srv.URL, "test-secret", srv.Client())
	service := NewService(repo, nil, client)
	result, err := service.ReverseShipment(context.Background(), id)
	if err != nil || result == nil || result.ID != ref {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if !reflect.DeepEqual(before, repo.value) {
		t.Fatal("read changed case/decision/hold state")
	}
	_, err = service.ReverseShipment(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrDependencyUnavailable) {
		t.Fatal("wrong repository identity accepted")
	}
	repo.value.ReverseShipmentID = ""
	result, err = service.ReverseShipment(context.Background(), id)
	if err != nil || result != nil {
		t.Fatal("no-reference case must return null without provider")
	}
	repo.value.ReverseShipmentID = ref
	repo.value.Decision = nil
	_, err = service.ReverseShipment(context.Background(), id)
	if !errors.Is(err, domain.ErrDependencyUnavailable) {
		t.Fatal("missing decision accepted")
	}
	_, err = service.ReverseShipment(context.Background(), uuid.Nil)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatal("nil case accepted")
	}
}
