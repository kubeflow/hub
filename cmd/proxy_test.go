package cmd

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	platformproxy "github.com/kubeflow/hub/internal/platform/proxy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseReadOnlyMode(t *testing.T) {
	testCases := []struct {
		name     string
		raw      string
		expected bool
	}{
		{name: "unset", raw: "", expected: false},
		{name: "false", raw: "false", expected: false},
		{name: "false uppercase", raw: "FALSE", expected: false},
		{name: "zero", raw: "0", expected: false},
		{name: "true", raw: "true", expected: true},
		{name: "TRUE", raw: "TRUE", expected: true},
		{name: "True", raw: "True", expected: true},
		{name: "t", raw: "t", expected: true},
		{name: "T", raw: "T", expected: true},
		{name: "one", raw: "1", expected: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			readOnly, err := parseReadOnlyMode(tc.raw)

			require.NoError(t, err)
			assert.Equal(t, tc.expected, readOnly)
		})
	}
}

func TestParseReadOnlyMode_InvalidValues(t *testing.T) {
	for _, raw := range []string{"yes", "no", "on", "off", "enable", "2", " true "} {
		t.Run(raw, func(t *testing.T) {
			readOnly, err := parseReadOnlyMode(raw)

			assert.Error(t, err)
			assert.False(t, readOnly)
			assert.Contains(t, err.Error(), "MR_READ_ONLY")
			assert.Contains(t, err.Error(), raw)
		})
	}
}

func TestReadOnlyHealthBeforeServiceInitialization(t *testing.T) {
	for _, raw := range []string{"", "false", "true", "1"} {
		t.Run("MR_READ_ONLY="+raw, func(t *testing.T) {
			mode, err := parseReadOnlyMode(raw)
			require.NoError(t, err)
			checker := &ConditionalModelRegistryHealthChecker{
				holder: &ModelRegistryServiceHolder{},
			}
			handler := platformproxy.GeneralReadinessHandlerWithReadOnly(mode, checker)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, httptest.NewRequest(
				http.MethodGet, "/readyz/health?format=json", nil,
			))
			require.Equal(t, http.StatusServiceUnavailable, rr.Code)
			var body map[string]any
			require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
			assert.Equal(t, mode, body["read_only"])
			assert.Equal(t, platformproxy.StatusFail, body["status"])
		})
	}
}

func TestListenAndServe_FinishesRunningRequests(t *testing.T) {
	address := make(chan string, 1)
	started := make(chan struct{})
	finish := make(chan struct{})
	server := &http.Server{
		Addr: "127.0.0.1:0",
		BaseContext: func(listener net.Listener) context.Context {
			address <- listener.Addr().String()
			return context.Background()
		},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(started)
			<-finish
			w.WriteHeader(http.StatusNoContent)
		}),
	}

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	served := make(chan error, 1)
	go func() { served <- listenAndServe(ctx, server) }()

	serverAddress := <-address
	status := make(chan int, 1)
	go func() {
		resp, err := http.Get("http://" + serverAddress)
		if err != nil {
			status <- 0
			return
		}
		_ = resp.Body.Close()
		status <- resp.StatusCode
	}()

	<-started
	stop()

	require.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", serverAddress)
		if err == nil {
			_ = conn.Close()
		}
		return err != nil
	}, 5*time.Second, 10*time.Millisecond, "new connections should be refused")
	select {
	case err := <-served:
		t.Fatalf("the server stopped before the end of the request: %v", err)
	default:
	}

	close(finish)
	assert.Equal(t, http.StatusNoContent, <-status)
	assert.NoError(t, <-served)
}

func TestListenAndServe_ReturnsListenError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()

	assert.Error(t, listenAndServe(t.Context(), &http.Server{Addr: listener.Addr().String()}))
}
