package httpapi

import (
	"encoding/json"
	"testing"

	careReturns "github.com/omamx/care-service/internal/returns"
	"github.com/stretchr/testify/require"
)

func TestCustomerReturnOnlyExposesRefundProgress(t *testing.T) {
	value := careReturns.Case{}
	require.NotContains(t, customerReturnDTO(value), "refund")
	value.CustomerRefund = &careReturns.CustomerRefund{Status: "SUCCEEDED", Amount: 25000, Currency: "VND"}
	body, err := json.Marshal(customerReturnDTO(value)["refund"])
	require.NoError(t, err)
	require.JSONEq(t, `{"status":"SUCCEEDED","amount_minor":25000,"currency":"VND"}`, string(body))
}
