package api

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/julienschmidt/httprouter"
	"github.com/kubeflow/hub/ui/bff/internal/config"
	"github.com/kubeflow/hub/ui/bff/internal/constants"
	"github.com/kubeflow/hub/ui/bff/internal/integrations/httpclient"
	k8s "github.com/kubeflow/hub/ui/bff/internal/integrations/kubernetes"
	"github.com/kubeflow/hub/ui/bff/internal/repositories"
	"github.com/stretchr/testify/require"
)

type catalogMiddlewareK8sClient struct {
	k8s.KubernetesClientInterface
}

func (catalogMiddlewareK8sClient) GetServiceDetailsByName(
	_ context.Context, _, _, _ string,
) (k8s.ServiceDetails, error) {
	return k8s.ServiceDetails{
		Name:           "model-catalog",
		ServiceDNSName: "127.0.0.1",
		HTTPPort:       1,
	}, nil
}

func TestAttachModelCatalogRESTClient_FederatedDevMode(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Catalog-Request", r.Host+r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	port := upstream.Listener.Addr().(*net.TCPAddr).Port

	app := &App{
		config: config.EnvConfig{
			DeploymentMode:     config.DeploymentModeFederated,
			DevMode:            true,
			DevModeCatalogPort: port,
		},
		logger: slog.Default(),
		kubernetesClientFactory: &k8s.StaticClientFactory{
			Client: catalogMiddlewareK8sClient{},
		},
		repositories: &repositories.Repositories{
			ModelCatalog: repositories.NewCatalogRepository(),
		},
	}

	handler := app.AttachModelCatalogRESTClient(func(w http.ResponseWriter, r *http.Request, _ httprouter.Params) {
		client, ok := r.Context().Value(constants.ModelCatalogHttpClientKey).(httpclient.HTTPClientInterface)
		require.True(t, ok, "middleware did not attach the catalog client")

		resp, err := client.GETRaw("/mcp_servers")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t,
			fmt.Sprintf("localhost:%d/api/mcp_catalog/v1alpha1/mcp_servers", port),
			resp.Header.Get("X-Catalog-Request"),
		)
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, McpServerListPath, nil)
	ctx := context.WithValue(req.Context(), constants.NamespaceHeaderParameterKey, "kubeflow")
	recorder := httptest.NewRecorder()
	handler(recorder, req.WithContext(ctx), nil)

	require.Equal(t, http.StatusNoContent, recorder.Code, recorder.Body.String())
}
