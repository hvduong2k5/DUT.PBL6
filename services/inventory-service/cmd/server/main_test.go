package main

import (
	"context"
	"dut-pbl6/inventory-service/internal/returninspection"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestReturnGoodsRouteDoesNotRedirectOrChangeLegacyRouting(t *testing.T) {
	legacy := http.NewServeMux()
	legacy.HandleFunc("/legacy/read", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	router := adminWithReturnGoods(legacy, returninspection.GoodsHandler(nil, returninspection.GoodsOptions{}))
	for _, path := range []string{returninspection.GoodsPath + "11111111-1111-4111-8111-111111111111/goods-receipt", returninspection.GoodsPath + "../other"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 404, w.Code)
		require.Empty(t, w.Header().Get("Location"))
		require.Contains(t, w.Body.String(), `"requestId"`)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/legacy/read", nil))
	require.Equal(t, 200, w.Code)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/legacy//read", nil))
	control := httptest.NewRecorder()
	legacy.ServeHTTP(control, httptest.NewRequest("GET", "/legacy//read", nil))
	require.Equal(t, control.Code, w.Code)
	require.Equal(t, control.Header().Get("Location"), w.Header().Get("Location"))
}

func TestReturnExaminationRouteIsStrictAndDoesNotInterceptCustodyOrLegacy(t *testing.T) {
	legacy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) })
	goods := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	router := adminWithReturnExaminations(adminWithReturnGoods(legacy, goods), returninspection.ExaminationHandler(nil, returninspection.GoodsOptions{}))
	for _, path := range []string{returninspection.GoodsPath + "11111111-1111-4111-8111-111111111111/examination", returninspection.GoodsPath + "../other/examination", returninspection.GoodsPath + "11111111-1111-4111-8111-111111111111/%65xamination"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 404, w.Code)
		require.Empty(t, w.Header().Get("Location"))
		require.Contains(t, w.Body.String(), `"requestId"`)
	}
	for _, tc := range []struct {
		path   string
		status int
	}{{"/legacy/read", 202}, {returninspection.GoodsPath + "11111111-1111-4111-8111-111111111111/goods-receipt", 204}} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		require.Equal(t, tc.status, w.Code)
	}
}

func TestDisposalRouteIsolationAndDefaultOff(t *testing.T) {
	legacy := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) })
	router := adminWithReturnDisposal(legacy, returninspection.DisposalHandler(nil, returninspection.GoodsOptions{}))
	for _, path := range []string{
		returninspection.GoodsPath + "11111111-1111-4111-8111-111111111111/disposal",
		returninspection.GoodsPath + "../other/disposal-proposals",
		returninspection.GoodsPath + "11111111-1111-4111-8111-111111111111/%64isposal",
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 404, w.Code)
		require.Empty(t, w.Header().Get("Location"))
		require.Contains(t, w.Body.String(), `"requestId"`)
	}
	for _, path := range []string{"/legacy/read", returninspection.GoodsPath + "11111111-1111-4111-8111-111111111111/examination", returninspection.GoodsPath + "11111111-1111-4111-8111-111111111111/goods-receipt"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 202, w.Code)
	}
}

func TestRecoveryUnaryServerInterceptor_NormalExecution(t *testing.T) {
	interceptor := recoveryUnaryServerInterceptor()
	ctx := context.Background()
	info := &grpc.UnaryServerInfo{FullMethod: "/inventory.v1.InventoryService/GetStockLevel"}

	handler := func(ctx context.Context, req any) (any, error) {
		return "success-resp", nil
	}

	resp, err := interceptor(ctx, "req", info, handler)
	require.NoError(t, err)
	assert.Equal(t, "success-resp", resp)
}

func TestRecoveryUnaryServerInterceptor_CatchesPanic_ReturnsInternalError(t *testing.T) {
	interceptor := recoveryUnaryServerInterceptor()
	ctx := context.Background()
	info := &grpc.UnaryServerInfo{FullMethod: "/inventory.v1.InventoryService/ReserveStock"}

	handler := func(ctx context.Context, req any) (any, error) {
		// Simulate unexpected runtime panic (e.g., nil pointer dereference)
		panic("nil pointer dereference simulation")
	}

	// Must NOT crash the process
	assert.NotPanics(t, func() {
		resp, err := interceptor(ctx, "req", info, handler)
		assert.Nil(t, resp)
		require.Error(t, err)

		st, ok := status.FromError(err)
		require.True(t, ok)
		assert.Equal(t, codes.Internal, st.Code())
		assert.Equal(t, "internal server error", st.Message())
	})
}

func TestRecoveryStreamServerInterceptor_NormalExecution(t *testing.T) {
	interceptor := recoveryStreamServerInterceptor()
	info := &grpc.StreamServerInfo{FullMethod: "/inventory.v1.InventoryService/StreamStock"}

	handler := func(srv any, ss grpc.ServerStream) error {
		return nil
	}

	err := interceptor(nil, nil, info, handler)
	require.NoError(t, err)
}

func TestRecoveryStreamServerInterceptor_CatchesPanic_ReturnsInternalError(t *testing.T) {
	interceptor := recoveryStreamServerInterceptor()
	info := &grpc.StreamServerInfo{FullMethod: "/inventory.v1.InventoryService/StreamStock"}

	handler := func(srv any, ss grpc.ServerStream) error {
		panic("stream unexpected panic")
	}

	assert.NotPanics(t, func() {
		err := interceptor(nil, nil, info, handler)
		require.Error(t, err)

		st, ok := status.FromError(err)
		require.True(t, ok)
		assert.Equal(t, codes.Internal, st.Code())
		assert.Equal(t, "internal server error", st.Message())
	})
}
