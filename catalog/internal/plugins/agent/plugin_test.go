package agent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentmodels "github.com/kubeflow/hub/catalog/internal/catalog/agentcatalog/models"
	"github.com/kubeflow/hub/catalog/internal/db/models"
	"github.com/kubeflow/hub/catalog/internal/plugin"
	"github.com/kubeflow/hub/internal/platform/datastore"
)

type stubAgentRepo struct {
	agentmodels.AgentRepository
	typeID int32
}

func (r *stubAgentRepo) GetTypeID() int32 { return r.typeID }

type stubAgentTemplateArtifactRepo struct {
	agentmodels.AgentTemplateArtifactRepository
}

type stubCatalogSourceRepo struct {
	models.CatalogSourceRepository
}

type stubPropertyOptionsRepo struct {
	models.PropertyOptionsRepository
}

func (r *stubPropertyOptionsRepo) List(_ models.PropertyOptionType, typeID int32) ([]models.PropertyOption, error) {
	return []models.PropertyOption{
		{
			TypeID:           typeID,
			Name:             "framework",
			IsCustomProperty: true,
			StringValue:      []string{fmt.Sprintf("type-%d", typeID)},
		},
	}, nil
}

type stubRepoSet struct {
	repos map[reflect.Type]any
}

func (s *stubRepoSet) TypeMap() map[string]int32 { return nil }

func (s *stubRepoSet) Repository(t reflect.Type) (any, error) {
	repo, ok := s.repos[t]
	if !ok {
		return nil, fmt.Errorf("missing repository for %v", t)
	}
	return repo, nil
}

func newAgentRepoSet(typeID int32) datastore.RepoSet {
	return &stubRepoSet{
		repos: map[reflect.Type]any{
			reflect.TypeFor[agentmodels.AgentRepository]():                 &stubAgentRepo{typeID: typeID},
			reflect.TypeFor[agentmodels.AgentTemplateArtifactRepository](): &stubAgentTemplateArtifactRepo{},
			reflect.TypeFor[models.CatalogSourceRepository]():              &stubCatalogSourceRepo{},
			reflect.TypeFor[models.PropertyOptionsRepository]():            &stubPropertyOptionsRepo{},
		},
	}
}

func TestAgentPlugin_ReconnectUpdatesServicesAndRoutes(t *testing.T) {
	p := &Plugin{}
	oldRepoSet := newAgentRepoSet(1)
	newRepoSet := newAgentRepoSet(99)

	require.NoError(t, p.Init(context.Background(), plugin.Config{RepoSet: oldRepoSet}))

	r1 := chi.NewRouter()
	require.NoError(t, p.RegisterRoutes(r1))

	rec1 := httptest.NewRecorder()
	r1.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/agent_catalog/v1/agents/filter_options", nil))
	require.Equal(t, http.StatusOK, rec1.Code)
	assert.Contains(t, rec1.Body.String(), `"type-1"`)

	require.NoError(t, p.Reconnect(context.Background(), plugin.Config{RepoSet: newRepoSet}))
	assert.Equal(t, int32(99), p.services.AgentRepository.GetTypeID())

	// Verify loader's services were updated by calling UpdateServices path via Reconnect,
	// and verify newly mounted routes serve the refreshed repository.
	r2 := chi.NewRouter()
	require.NoError(t, p.RegisterRoutes(r2))

	rec2 := httptest.NewRecorder()
	r2.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/agent_catalog/v1/agents/filter_options", nil))
	require.Equal(t, http.StatusOK, rec2.Code)
	assert.Contains(t, rec2.Body.String(), `"type-99"`)
	assert.NotContains(t, rec2.Body.String(), `"type-1"`)
}
