package repositories

import (
	"context"
	"errors"
	"strings"
	"testing"

	k8s "github.com/kubeflow/hub/ui/bff/internal/integrations/kubernetes"
	"github.com/kubeflow/hub/ui/bff/internal/models"
	corev1 "k8s.io/api/core/v1"
)

// userSourcesYAML is the source list already present in the user-managed
// ConfigMap, so a test can tell whether a create replaced it.
const userSourcesYAML = `catalogs:
  - name: Custom yaml
    id: custom_yaml_models
    type: yaml
    enabled: true
    properties:
      yamlCatalogPath: custom_yaml_models.yaml
`

// configMapOnlyCatalogClient serves the catalog source ConfigMaps and records the
// write, so the settings repositories can be exercised without a cluster.
type configMapOnlyCatalogClient struct {
	k8s.KubernetesClientInterface
	userCM corev1.ConfigMap
}

func newConfigMapOnlyCatalogClient(reservedKey string) *configMapOnlyCatalogClient {
	return &configMapOnlyCatalogClient{
		userCM: corev1.ConfigMap{Data: map[string]string{reservedKey: userSourcesYAML}},
	}
}

func (c *configMapOnlyCatalogClient) GetAllCatalogSourceConfigs(context.Context, string) (corev1.ConfigMap, corev1.ConfigMap, error) {
	return corev1.ConfigMap{}, *c.userCM.DeepCopy(), nil
}

func (c *configMapOnlyCatalogClient) UpdateCatalogSourceConfig(_ context.Context, _ string, cm *corev1.ConfigMap) error {
	c.userCM = *cm.DeepCopy()
	return nil
}

func (c *configMapOnlyCatalogClient) GetAllMcpCatalogSourceConfigs(context.Context, string) (corev1.ConfigMap, corev1.ConfigMap, error) {
	return corev1.ConfigMap{}, *c.userCM.DeepCopy(), nil
}

func (c *configMapOnlyCatalogClient) UpdateMcpCatalogSourceConfig(_ context.Context, _ string, cm *corev1.ConfigMap) error {
	c.userCM = *cm.DeepCopy()
	return nil
}

func TestCreateCatalogSourceConfigRejectsReservedId(t *testing.T) {
	client := newConfigMapOnlyCatalogClient(k8s.CatalogSourceKey)

	_, err := NewModelCatalogSettingsRepository().CreateCatalogSourceConfig(
		context.Background(), client, "kubeflow",
		models.CatalogSourceConfigPayload{
			Id:      strings.TrimSuffix(k8s.CatalogSourceKey, ".yaml"),
			Name:    "Reserved",
			Type:    CatalogTypeYaml,
			Enabled: boolPtr(true),
			Yaml:    stringPtr("catalogs: []\n"),
		},
	)
	if got := client.userCM.Data[k8s.CatalogSourceKey]; got != userSourcesYAML {
		t.Fatalf("source list was overwritten by the request body: %q", got)
	}
	if !errors.Is(err, ErrCatalogIdReserved) {
		t.Fatalf("expected ErrCatalogIdReserved, got %v", err)
	}
}

func TestCreateMcpCatalogSourceConfigRejectsReservedId(t *testing.T) {
	client := newConfigMapOnlyCatalogClient(k8s.McpCatalogSourceKey)

	_, err := NewMcpCatalogSettingsRepository().CreateMcpCatalogSourceConfig(
		context.Background(), client, "kubeflow",
		models.McpCatalogSourceConfigPayload{
			Id:      strings.TrimSuffix(k8s.McpCatalogSourceKey, ".yaml"),
			Name:    "Reserved",
			Type:    McpCatalogTypeYaml,
			Enabled: boolPtr(true),
			Yaml:    stringPtr("mcpServers: []\n"),
		},
	)
	if got := client.userCM.Data[k8s.McpCatalogSourceKey]; got != userSourcesYAML {
		t.Fatalf("source list was overwritten by the request body: %q", got)
	}
	if !errors.Is(err, ErrCatalogIdReserved) {
		t.Fatalf("expected ErrCatalogIdReserved, got %v", err)
	}
}
