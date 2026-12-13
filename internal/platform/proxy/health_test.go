package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fixedHealthChecker struct {
	status string
}

func (c fixedHealthChecker) Check() HealthCheck {
	return HealthCheck{
		Name: "test", Status: c.status, Message: "check failed",
	}
}

func TestGeneralReadinessHandlerWithReadOnly(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mode   bool
		status string
		code   int
	}{
		{"writable healthy", false, StatusPass, http.StatusOK},
		{"readonly healthy", true, StatusPass, http.StatusOK},
		{"writable unhealthy", false, StatusFail, http.StatusServiceUnavailable},
		{"readonly unhealthy", true, StatusFail, http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := GeneralReadinessHandlerWithReadOnly(
				tc.mode, fixedHealthChecker{status: tc.status},
			)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, httptest.NewRequest(
				http.MethodGet, "/readyz/health?format=json", nil,
			))
			require.Equal(t, tc.code, rr.Code)
			assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))
			var body map[string]any
			require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
			value, exists := body["read_only"]
			require.True(t, exists)
			assert.Equal(t, tc.mode, value)
			assert.Equal(t, tc.status, body["status"])
			checks, ok := body["checks"].(map[string]any)
			require.True(t, ok)
			assert.Contains(t, checks, "test")
			assert.Contains(t, checks, HealthCheckMeta)
		})
	}
}

func TestGeneralReadinessHandlerCompatibility(t *testing.T) {
	for _, mode := range []bool{false, true} {
		for _, checkStatus := range []string{StatusPass, StatusFail} {
			for _, request := range []struct{ method, path string }{
				{http.MethodGet, "/readyz/health"},
				{http.MethodGet, "/readyz/health?format=text"},
				{http.MethodPost, "/readyz/health?format=json"},
				{http.MethodHead, "/readyz/health?format=json"},
				{http.MethodOptions, "/readyz/health?format=json"},
			} {
				checker := fixedHealthChecker{status: checkStatus}
				oldResponse, newResponse := httptest.NewRecorder(), httptest.NewRecorder()
				GeneralReadinessHandler(checker).ServeHTTP(oldResponse,
					httptest.NewRequest(request.method, request.path, nil))
				GeneralReadinessHandlerWithReadOnly(mode, checker).ServeHTTP(newResponse,
					httptest.NewRequest(request.method, request.path, nil))
				assert.Equal(t, oldResponse.Code, newResponse.Code)
				assert.Equal(t, oldResponse.Header(), newResponse.Header())
				assert.Equal(t, oldResponse.Body.String(), newResponse.Body.String())
			}
		}
	}
	rr := httptest.NewRecorder()
	GeneralReadinessHandler().ServeHTTP(rr, httptest.NewRequest(
		http.MethodGet, "/readyz/isDirty?format=json", nil,
	))
	require.Equal(t, http.StatusOK, rr.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.NotContains(t, body, "read_only")
}
