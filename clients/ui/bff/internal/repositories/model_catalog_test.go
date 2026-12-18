package repositories

import (
	"context"
	"testing"

	k8s "github.com/kubeflow/hub/ui/bff/internal/integrations/kubernetes"
	"github.com/stretchr/testify/require"
)

type modelCatalogKubernetesClient struct {
	k8s.KubernetesClientInterface
	serviceDetails k8s.ServiceDetails
}

func (client *modelCatalogKubernetesClient) GetServiceDetailsByName(sessionCtx context.Context, namespace string, serviceName string, serviceType string) (k8s.ServiceDetails, error) {
	return client.serviceDetails, nil
}

func TestModelCatalogRepository_ServiceDNS(t *testing.T) {
	client := &modelCatalogKubernetesClient{
		serviceDetails: k8s.ServiceDetails{
			Name:                "model-catalog",
			ClusterIP:           "10.0.0.15",
			ServiceDNSName:      "model-catalog.rhoai-model-registries.svc",
			HTTPPort:            8443,
			IsHTTPS:             true,
			ExternalAddressRest: "rh-ai.apps.example.com/catalog",
		},
	}

	modelCatalog, err := NewCatalogRepository().GetModelCatalog(t.Context(), client, "rhoai-model-registries")

	require.NoError(t, err)
	require.Equal(t, "https://model-catalog.rhoai-model-registries.svc:8443/api/model_catalog/v1alpha1", modelCatalog.ServerAddress)
}

func TestModelCatalogRepository_APIPaths(t *testing.T) {
	repository := NewCatalogRepository()
	const host = "model-catalog.test.svc.cluster.local"
	for path, want := range map[string]string{
		ModelCatalogAPIPath: "/api/model_catalog/v1alpha1",
		McpCatalogAPIPath:   "/api/mcp_catalog/v1alpha1",
		AgentCatalogAPIPath: "/api/agent_catalog/v1alpha1",
	} {
		require.Equal(t, "https://"+host+":8443"+want, repository.ResolveServerAddress(host, 8443, true, path))
	}
}

func TestModelCatalogRepository_ClientSuppliedHost(t *testing.T) {
	client := &modelCatalogKubernetesClient{
		serviceDetails: k8s.ServiceDetails{
			Name:           "model-catalog-test",
			ServiceDNSName: "127.0.0.1",
			HTTPPort:       8443,
			IsHTTPS:        true,
		},
	}

	modelCatalog, err := NewCatalogRepository().GetModelCatalog(t.Context(), client, "rhoai-model-registries")

	require.NoError(t, err)
	require.Equal(t, "https://127.0.0.1:8443/api/model_catalog/v1alpha1", modelCatalog.ServerAddress)
}
