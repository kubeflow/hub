package middleware

import (
	"encoding/json"
	"net/http"

	"github.com/golang/glog"
	platformmw "github.com/kubeflow/hub/internal/platform/server/middleware"
)

// readOnlyMessage is the message returned when a write is attempted in read-only mode.
const readOnlyMessage = "Model Registry is running in read-only mode."

// ReadOnlyMiddleware returns a middleware that rejects write requests with
// 403 Forbidden when readOnly is true. When readOnly is false the returned
// middleware is a no-op.
//
// Only GET, HEAD, and OPTIONS requests are allowed through; every other
// method, including unknown ones, is rejected before the request body is
// read or any service is invoked.
func ReadOnlyMiddleware(readOnly bool) func(http.Handler) http.Handler {
	if !readOnly {
		return func(next http.Handler) http.Handler {
			return next
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
			default:
				returnForbiddenError(w)
			}
		})
	}
}

// returnForbiddenError sends a standardized 403 Forbidden response
func returnForbiddenError(w http.ResponseWriter) {
	glog.Infof("Rejected write request: %s", readOnlyMessage)

	errorResponse := struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{
		Code:    "Forbidden",
		Message: readOnlyMessage,
	}

	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(http.StatusForbidden)
	if err := json.NewEncoder(w).Encode(errorResponse); err != nil {
		glog.Errorf("Error encoding JSON error response: %v", err)
	}
}

// WrapWithValidation wraps a handler with CORS, read-only guard, and
// validation middleware, in that order.
// If corsAllowedOrigins is empty, CORS is disabled (no cross-origin headers are added).
// If readOnly is true, only GET, HEAD, and OPTIONS requests reach the handler.
func WrapWithValidation(corsAllowedOrigins []string, readOnly bool, handler http.Handler) http.Handler {
	handler = platformmw.ValidationMiddleware(handler)
	handler = ReadOnlyMiddleware(readOnly)(handler)

	return platformmw.CORSMiddleware(corsAllowedOrigins)(handler)
}
