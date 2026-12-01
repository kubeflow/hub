package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReadOnlyMiddleware_Disabled_PassesEveryMethodThrough(t *testing.T) {
	methods := []string{
		http.MethodGet, http.MethodHead, http.MethodOptions,
		http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
		"PROPFIND", "UNKNOWN",
	}

	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			handler := ReadOnlyMiddleware(false)(stubHandler())

			req := httptest.NewRequest(method, "/api/model_registry/v1/registered_models", nil)
			rr := httptest.NewRecorder()

			handler.ServeHTTP(rr, req)

			assert.Equal(t, http.StatusOK, rr.Code)
			assert.Equal(t, "OK", rr.Body.String())
		})
	}
}

func TestReadOnlyMiddleware_Enabled_AllowsSafeMethods(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		t.Run(method, func(t *testing.T) {
			handler := ReadOnlyMiddleware(true)(stubHandler())

			req := httptest.NewRequest(method, "/api/model_registry/v1/registered_models", nil)
			rr := httptest.NewRecorder()

			handler.ServeHTTP(rr, req)

			assert.Equal(t, http.StatusOK, rr.Code)
		})
	}
}

func TestReadOnlyMiddleware_Enabled_BlocksWriteMethods(t *testing.T) {
	methods := []string{
		http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
		"PROPFIND", "UNKNOWN",
	}

	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			invoked := false
			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				invoked = true
			})

			handler := ReadOnlyMiddleware(true)(next)

			// Give the request a body to prove it is not read by the guard.
			req := httptest.NewRequest(method, "/api/model_registry/v1/registered_models",
				strings.NewReader(`{"name":"puppet"}`))
			rr := httptest.NewRecorder()

			handler.ServeHTTP(rr, req)

			assert.False(t, invoked, "downstream handler must not be invoked")
			assert.Equal(t, http.StatusForbidden, rr.Code)
			assert.Equal(t, "application/json; charset=UTF-8", rr.Header().Get("Content-Type"))
			assert.JSONEq(t,
				`{"code":"Forbidden","message":"Model Registry is running in read-only mode."}`,
				rr.Body.String())
		})
	}
}

func TestWrapWithValidation_ReadOnly_ComposesAfterCORSAndBeforeValidation(t *testing.T) {
	handler := WrapWithValidation([]string{"https://dashboard.example.com"}, true, stubHandler())

	t.Run("GET passes CORS headers and reaches handler", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/model_registry/v1alpha3/registered_models", nil)
		req.Header.Set("Origin", "https://dashboard.example.com")
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Equal(t, "https://dashboard.example.com", rr.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("OPTIONS preflight still handled by CORS", func(t *testing.T) {
		req := httptest.NewRequest("OPTIONS", "/api/model_registry/v1/registered_models", nil)
		req.Header.Set("Origin", "https://dashboard.example.com")
		req.Header.Set("Access-Control-Request-Method", "POST")
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Equal(t, "https://dashboard.example.com", rr.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("blocked write returns 403 without validation", func(t *testing.T) {
		// A null byte in the query would trigger the validation middleware with 400;
		// the read-only guard must reject with 403 before validation runs.
		req := httptest.NewRequest("POST", "/api/model_registry/v1/registered_models?name=x%00", nil)
		req.Header.Set("Origin", "https://dashboard.example.com")
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.JSONEq(t,
			`{"code":"Forbidden","message":"Model Registry is running in read-only mode."}`,
			rr.Body.String())
	})

	t.Run("GET with invalid query still validated", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/model_registry/v1/registered_models?name=x%00", nil)
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
	})
}

func TestWrapWithValidation_ReadOnly_AppliesToAllPaths(t *testing.T) {
	handler := WrapWithValidation(nil, true, stubHandler())

	paths := []string{
		"/api/model_registry/v1/registered_models",
		"/api/model_registry/v1alpha3/registered_models",
		"/api/model_registry/v1/registered_models/42/versions",
		"/api/model_registry/v1alpha3/model_artifacts/7",
		"/unknown/path",
		"/",
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest("POST", path, strings.NewReader(`{"name":"puppet"}`))
			rr := httptest.NewRecorder()

			handler.ServeHTTP(rr, req)

			assert.Equal(t, http.StatusForbidden, rr.Code, "write to %s must be blocked", path)
		})
	}
}
