package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kubeflow/hub/ui/bff/internal/config"
	"github.com/kubeflow/hub/ui/bff/internal/constants"
	k8s "github.com/kubeflow/hub/ui/bff/internal/integrations/kubernetes"
	"github.com/kubeflow/hub/ui/bff/internal/mocks"
	"github.com/kubeflow/hub/ui/bff/internal/repositories"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubAgentAuthzK8sClient struct {
	k8s.KubernetesClientInterface
	allowList         bool
	serviceLookupSeen bool
}

func (s *stubAgentAuthzK8sClient) CanListServicesInNamespace(_ context.Context, _ *k8s.RequestIdentity, _ string) (bool, error) {
	return s.allowList, nil
}

func (s *stubAgentAuthzK8sClient) GetSelfSubjectRulesReview(_ context.Context, _ *k8s.RequestIdentity, _ string) ([]string, error) {
	return nil, nil
}

func (s *stubAgentAuthzK8sClient) GetServiceDetailsByName(_ context.Context, _, serviceName, _ string) (k8s.ServiceDetails, error) {
	s.serviceLookupSeen = true
	return k8s.ServiceDetails{
		Name:      serviceName,
		ClusterIP: "127.0.0.1",
		HTTPPort:  8080,
	}, nil
}

type stubAgentAuthzClientFactory struct {
	client k8s.KubernetesClientInterface
}

func (f *stubAgentAuthzClientFactory) GetClient(_ context.Context) (k8s.KubernetesClientInterface, error) {
	return f.client, nil
}

func (f *stubAgentAuthzClientFactory) ExtractRequestIdentity(httpHeader http.Header) (*k8s.RequestIdentity, error) {
	userID := httpHeader.Get(constants.KubeflowUserIDHeader)
	if userID == "" {
		userID = "user@example.com"
	}
	return &k8s.RequestIdentity{UserID: userID}, nil
}

func (f *stubAgentAuthzClientFactory) ValidateRequestIdentity(_ *k8s.RequestIdentity) error {
	return nil
}

func TestAgentCatalogRoutesRequireListServiceAccess(t *testing.T) {
	catalogMock, err := mocks.NewModelCatalogClientMock(nil)
	require.NoError(t, err)

	endpoints := []string{
		"/api/v1/agent_catalog/agents?namespace=kubeflow",
		"/api/v1/agent_catalog/agents_filter_options?namespace=kubeflow",
		"/api/v1/agent_catalog/agents/1?namespace=kubeflow",
		"/api/v1/agent_catalog/agents/1/artifacts?namespace=kubeflow",
	}

	t.Run("rejects unauthorized user with 403 before catalog client lookup", func(t *testing.T) {
		k8sClient := &stubAgentAuthzK8sClient{allowList: false}
		app := &App{
			config:                  config.EnvConfig{DeploymentMode: config.DeploymentModeStandalone},
			logger:                  slog.New(slog.NewTextHandler(io.Discard, nil)),
			kubernetesClientFactory: &stubAgentAuthzClientFactory{client: k8sClient},
			repositories:            repositories.NewRepositories(nil, catalogMock),
		}
		handler := app.Routes()

		for _, endpoint := range endpoints {
			req := httptest.NewRequest(http.MethodGet, endpoint, nil)
			req.Header.Set(constants.KubeflowUserIDHeader, "unauthorized@example.com")
			rr := httptest.NewRecorder()

			handler.ServeHTTP(rr, req)

			assert.Equal(t, http.StatusForbidden, rr.Code, "endpoint %s should return 403", endpoint)
		}
		assert.False(t, k8sClient.serviceLookupSeen, "AttachModelCatalogRESTClient must not run when RBAC rejects access")
	})

	t.Run("allows authorized user through to agent catalog handlers", func(t *testing.T) {
		k8sClient := &stubAgentAuthzK8sClient{allowList: true}
		app := &App{
			config:                  config.EnvConfig{DeploymentMode: config.DeploymentModeStandalone},
			logger:                  slog.New(slog.NewTextHandler(io.Discard, nil)),
			kubernetesClientFactory: &stubAgentAuthzClientFactory{client: k8sClient},
			repositories:            repositories.NewRepositories(nil, catalogMock),
		}
		handler := app.Routes()

		for _, endpoint := range endpoints {
			req := httptest.NewRequest(http.MethodGet, endpoint, nil)
			req.Header.Set(constants.KubeflowUserIDHeader, "authorized@example.com")
			rr := httptest.NewRecorder()

			handler.ServeHTTP(rr, req)

			assert.Equal(t, http.StatusOK, rr.Code, "endpoint %s should return 200 for authorized user", endpoint)
		}
		assert.True(t, k8sClient.serviceLookupSeen)
	})
}
