package postgres

import (
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/omamx/care-service/internal/transport/httpapi"
	"github.com/stretchr/testify/require"
)

func TestRefundStatusStaffReadHidesPaymentDataAndRequiresViewPermission(t *testing.T) {
	ctx, _, repo, value := approvedRefund(t)
	status, err := repo.RefundStatus(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, "APPROVED", status.Status)
	require.EqualValues(t, 45000, status.AmountMinor)
	require.Len(t, status.History, 1)
	_, err = repo.RefundStatus(ctx, uuid.New())
	require.Error(t, err)

	staff := &intakeStaff{actor: httpapi.Actor{ID: uuid.New(), PrincipalType: "EMPLOYEE", Permissions: map[string]struct{}{"RETURN_CASE_VIEW": {}}}}
	cfg := httpapi.RouterConfig{StaffAuthenticator: staff, InternalToken: "trusted-gateway-only", ReturnRefundHandler: &httpapi.ReturnRefundHandler{Repository: repo}}
	path := "/api/v1/admin/returns/cases/" + value.ID.String() + "/refund"
	call := func(url string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", url, nil)
		r.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		httpapi.NewRouter(cfg).ServeHTTP(w, r)
		return w
	}
	out := call(path)
	require.Equal(t, 200, out.Code, out.Body.String())
	require.Equal(t, "no-store", out.Header().Get("Cache-Control"))
	for _, private := range []string{"bank", "beneficiary", "account", "customer_id", "original_payment_reference"} {
		require.NotContains(t, out.Body.String(), private)
	}
	require.Equal(t, 404, call("/api/v1/admin/returns/cases/"+uuid.NewString()+"/refund").Code)
	require.Equal(t, 400, call(path+"?x=1").Code)
	delete(staff.actor.Permissions, "RETURN_CASE_VIEW")
	require.Equal(t, 403, call(path).Code)
	staff.actor.PrincipalType = "CUSTOMER"
	staff.actor.Permissions["RETURN_CASE_VIEW"] = struct{}{}
	require.Equal(t, 403, call(path).Code)
}
