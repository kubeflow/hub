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
	port int32
}

func (c catalogMiddlewareK8sClient) GetServiceDetailsByName(
	_ context.Context, _, _, _ string,
) (k8s.ServiceDetails, error) {
	return k8s.ServiceDetails{
		Name:           "model-catalog",
		ServiceDNSName: "127.0.0.1",
		ClusterIP:      "localhost",
		HTTPPort:       c.port,
	}, nil
}

func TestAttachModelCatalogRESTClient_Federated(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Catalog-Request", r.Host+r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	port := upstream.Listener.Addr().(*net.TCPAddr).Port

	for _, tc := range []struct {
		name                  string
		devMode               bool
		devPort               int
		servicePort           int32
		route, resource, want string
	}{
		{
			name:        "production uses discovered service",
			devPort:     1,
			servicePort: int32(port),
			route:       CatalogModelListPath,
			resource:    "/models",
			want:        fmt.Sprintf("127.0.0.1:%d/api/model_catalog/v1alpha1/models", port),
		},
		{
			name:        "dev uses local port forward",
			devMode:     true,
			devPort:     port,
			servicePort: 1,
			route:       McpServerListPath,
			resource:    "/mcp_servers",
			want:        fmt.Sprintf("localhost:%d/api/mcp_catalog/v1alpha1/mcp_servers", port),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{
				config: config.EnvConfig{
					DeploymentMode:     config.DeploymentModeFederated,
					DevMode:            tc.devMode,
					DevModeCatalogPort: tc.devPort,
				},
				logger: slog.Default(),
				kubernetesClientFactory: &k8s.StaticClientFactory{
					Client: catalogMiddlewareK8sClient{port: tc.servicePort},
				},
				repositories: &repositories.Repositories{
					ModelCatalog: repositories.NewCatalogRepository(),
				},
			}

			handler := app.AttachModelCatalogRESTClient(func(w http.ResponseWriter, r *http.Request, _ httprouter.Params) {
				client, ok := r.Context().Value(constants.ModelCatalogHttpClientKey).(httpclient.HTTPClientInterface)
				require.True(t, ok, "middleware did not attach the catalog client")

				resp, err := client.GETRaw(tc.resource)
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.StatusCode)
				require.Equal(t, tc.want, resp.Header.Get("X-Catalog-Request"))
				w.WriteHeader(http.StatusNoContent)
			})

			req := httptest.NewRequest(http.MethodGet, tc.route, nil)
			ctx := context.WithValue(req.Context(), constants.NamespaceHeaderParameterKey, "kubeflow")
			recorder := httptest.NewRecorder()
			handler(recorder, req.WithContext(ctx), nil)

			require.Equal(t, http.StatusNoContent, recorder.Code, recorder.Body.String())
		})
	}
}
