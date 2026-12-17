package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/julienschmidt/httprouter"
	"github.com/kubeflow/hub/pkg/openapi"
	"github.com/kubeflow/hub/ui/bff/internal/config"
	"github.com/kubeflow/hub/ui/bff/internal/constants"
	"github.com/kubeflow/hub/ui/bff/internal/integrations/httpclient"
	k8s "github.com/kubeflow/hub/ui/bff/internal/integrations/kubernetes"
	"github.com/kubeflow/hub/ui/bff/internal/repositories"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type spyK8sFactoryForErrorReturns struct {
	getClientCalled bool
}

func (f *spyK8sFactoryForErrorReturns) GetClient(_ context.Context) (k8s.KubernetesClientInterface, error) {
	f.getClientCalled = true
	return nil, context.Canceled
}

func (f *spyK8sFactoryForErrorReturns) ExtractRequestIdentity(_ http.Header) (*k8s.RequestIdentity, error) {
	return &k8s.RequestIdentity{UserID: "user@example.com"}, nil
}

func (f *spyK8sFactoryForErrorReturns) ValidateRequestIdentity(_ *k8s.RequestIdentity) error {
	return nil
}

type spyMRClientForErrorReturns struct {
	repositories.ModelRegistryClientInterface
	createVersionCalled bool
}

func (s *spyMRClientForErrorReturns) CreateModelVersionForRegisteredModel(_ httpclient.HTTPClientInterface, _ string, _ []byte) (*openapi.ModelVersion, error) {
	s.createVersionCalled = true
	return openapi.NewModelVersion("v1", "1"), nil
}

type spyHTTPClientForErrorReturns struct {
	httpclient.HTTPClientInterface
}

func TestAttachModelRegistryRESTClient_ReturnsOnMissingNamespace(t *testing.T) {
	k8sFactory := &spyK8sFactoryForErrorReturns{}
	app := &App{
		logger:                  slog.New(slog.NewTextHandler(io.Discard, nil)),
		kubernetesClientFactory: k8sFactory,
		repositories:            repositories.NewRepositories(nil, nil),
	}

	nextCalled := false
	handler := app.AttachModelRegistryRESTClient(func(w http.ResponseWriter, _ *http.Request, _ httprouter.Params) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/model_registry/mr-1/registered_models", nil)
	rr := httptest.NewRecorder()
	handler(rr, req, httprouter.Params{{Key: ModelRegistryId, Value: "mr-1"}})

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.False(t, k8sFactory.getClientCalled, "GetClient must not be called when namespace is missing")
	assert.False(t, nextCalled, "downstream handler must not be called when namespace is missing")

	var errEnv ErrorEnvelope
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &errEnv), "response must be a single valid JSON envelope")
}

func TestGetAllModelRegistriesHandler_ReturnsOnMissingNamespace(t *testing.T) {
	k8sFactory := &spyK8sFactoryForErrorReturns{}
	app := &App{
		logger:                  slog.New(slog.NewTextHandler(io.Discard, nil)),
		kubernetesClientFactory: k8sFactory,
		repositories:            repositories.NewRepositories(nil, nil),
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/model_registry", nil)
	rr := httptest.NewRecorder()
	app.GetAllModelRegistriesHandler(rr, req, nil)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.False(t, k8sFactory.getClientCalled, "GetClient must not be called when namespace is missing")

	var errEnv ErrorEnvelope
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &errEnv), "response must be a single valid JSON envelope")
}

func TestModelRegistrySettingsHandlers_ReturnOnMissingNamespace(t *testing.T) {
	app := &App{
		logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		repositories: repositories.NewRepositories(nil, nil),
	}

	cases := []struct {
		name    string
		method  string
		body    string
		handler func(http.ResponseWriter, *http.Request, httprouter.Params)
	}{
		{
			name:    "GetAllModelRegistriesSettingsHandler",
			method:  http.MethodGet,
			handler: app.GetAllModelRegistriesSettingsHandler,
		},
		{
			name:    "GetModelRegistrySettingsHandler",
			method:  http.MethodGet,
			handler: app.GetModelRegistrySettingsHandler,
		},
		{
			name:    "CreateModelRegistrySettingsHandler",
			method:  http.MethodPost,
			body:    `{"data":{"modelRegistry":{"metadata":{"name":"mr"}}}}`,
			handler: app.CreateModelRegistrySettingsHandler,
		},
		{
			name:    "UpdateModelRegistrySettingsHandler",
			method:  http.MethodPatch,
			handler: app.UpdateModelRegistrySettingsHandler,
		},
		{
			name:    "DeleteModelRegistrySettingsHandler",
			method:  http.MethodDelete,
			handler: app.DeleteModelRegistrySettingsHandler,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/api/v1/settings/model_registry", bytes.NewBufferString(tc.body))
			rr := httptest.NewRecorder()
			tc.handler(rr, req, httprouter.Params{{Key: ModelRegistryId, Value: "mr-1"}})

			assert.Equal(t, http.StatusBadRequest, rr.Code)

			var errEnv ErrorEnvelope
			require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &errEnv), "response must be a single valid JSON envelope without a second body written")
		})
	}
}

func TestCreateModelVersionForRegisteredModelHandler_ReturnsOnValidationError(t *testing.T) {
	spyMR := &spyMRClientForErrorReturns{}
	app := &App{
		logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		repositories: repositories.NewRepositories(spyMR, nil),
	}

	// Missing required Name triggers validation.ValidateModelVersion error.
	body := `{"data":{"name":"","registeredModelId":"1"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/model_registry/mr-1/registered_models/1/versions?namespace=kubeflow", bytes.NewBufferString(body))
	ctx := context.WithValue(req.Context(), constants.ModelRegistryHttpClientKey, &spyHTTPClientForErrorReturns{})
	req = req.WithContext(ctx)

	rr := httptest.NewRecorder()
	app.CreateModelVersionForRegisteredModelHandler(rr, req, httprouter.Params{
		{Key: ModelRegistryId, Value: "mr-1"},
		{Key: RegisteredModelId, Value: "1"},
	})

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.False(t, spyMR.createVersionCalled, "upstream CreateModelVersionForRegisteredModel must not be called on validation error")

	var errEnv ErrorEnvelope
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &errEnv), "response must be a single valid JSON envelope")
}

func TestStaticFileHandler_ClosesOpenedFileHandle(t *testing.T) {
	tmpDir := t.TempDir()
	assetPath := filepath.Join(tmpDir, "app.js")
	require.NoError(t, os.WriteFile(assetPath, []byte("console.log('ok');"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "index.html"), []byte("<html></html>"), 0644))

	app := &App{
		config: config.EnvConfig{
			DeploymentMode:  config.DeploymentModeStandalone,
			StaticAssetsDir: tmpDir,
		},
		logger:                  slog.New(slog.NewTextHandler(io.Discard, nil)),
		kubernetesClientFactory: &spyK8sFactoryForErrorReturns{},
		repositories:            repositories.NewRepositories(nil, nil),
	}
	handler := app.Routes()

	req := httptest.NewRequest(http.MethodGet, "/app.js", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "console.log('ok');")

	// On Windows, os.Remove fails if any open file handle remains unclosed.
	require.NoError(t, os.Remove(assetPath), "static file handle must be closed after serving")
}
