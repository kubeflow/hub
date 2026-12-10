package v1

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/kubeflow/hub/catalog/internal/catalog/agentcatalog"
	agentmodels "github.com/kubeflow/hub/catalog/internal/catalog/agentcatalog/models"
	"github.com/kubeflow/hub/catalog/internal/catalog/basecatalog"
	model "github.com/kubeflow/hub/catalog/pkg/openapi"
	dbmodels "github.com/kubeflow/hub/internal/platform/db/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubAgentRepo struct {
	capturedListOpts *agentmodels.AgentListOptions
	listCalled       bool
}

func (s *stubAgentRepo) GetByID(_ int32) (agentmodels.Agent, error) {
	return nil, errors.New("not implemented")
}

func (s *stubAgentRepo) GetByName(_ string) (agentmodels.Agent, error) {
	return nil, errors.New("not implemented")
}

func (s *stubAgentRepo) List(listOptions *agentmodels.AgentListOptions) (*dbmodels.ListWrapper[agentmodels.Agent], error) {
	s.listCalled = true
	s.capturedListOpts = listOptions
	return &dbmodels.ListWrapper[agentmodels.Agent]{}, nil
}

func (s *stubAgentRepo) Save(_ agentmodels.Agent) (agentmodels.Agent, error) {
	return nil, errors.New("not implemented")
}

func (s *stubAgentRepo) DeleteBySource(_ string) error {
	return errors.New("not implemented")
}

func (s *stubAgentRepo) DeleteByID(_ int32) error {
	return errors.New("not implemented")
}

func (s *stubAgentRepo) GetDistinctSourceIDs() ([]string, error) {
	return nil, errors.New("not implemented")
}

func (s *stubAgentRepo) GetTypeID() int32 {
	return 0
}

func newTestAgentSources(t *testing.T) *agentcatalog.AgentSourceCollection {
	t.Helper()
	sc := agentcatalog.NewAgentSourceCollection()
	err := sc.Merge("test-origin", map[string]basecatalog.PluginSource{
		"src-prod": {
			ID:     "src-prod",
			Name:   "Prod Agents",
			Labels: []string{"prod"},
		},
		"src-dev": {
			ID:     "src-dev",
			Name:   "Dev Agents",
			Labels: []string{"dev"},
		},
	})
	require.NoError(t, err)
	return sc
}

func TestFindAgentsRejectsSourceAndSourceLabelTogether(t *testing.T) {
	service := NewAgentCatalogServiceAPIService(nil, nil)

	resp, err := service.FindAgents(context.Background(), "", "", []string{"src-prod"}, []string{"prod"}, "", "", "", "", "")

	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.Code)
	assert.Contains(t, err.Error(), "source and sourceLabel cannot be used together")
}

func TestFindAgentsEmptySourceNormalizesToNilAndAllowsSourceLabel(t *testing.T) {
	sources := newTestAgentSources(t)
	repo := &stubAgentRepo{}
	provider := agentcatalog.NewDBAgentCatalog(agentcatalog.Services{AgentRepository: repo}, sources)
	service := NewAgentCatalogServiceAPIService(provider, sources)

	t.Run("empty source with matching sourceLabel filters by resolved source ID", func(t *testing.T) {
		*repo = stubAgentRepo{}

		resp, err := service.FindAgents(context.Background(), "", "", []string{""}, []string{"prod"}, "", "", "", "", "")

		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.Code)
		require.True(t, repo.listCalled)
		require.NotNil(t, repo.capturedListOpts.SourceIDs)
		assert.Equal(t, []string{"src-prod"}, *repo.capturedListOpts.SourceIDs)
	})

	t.Run("empty source with unmatched sourceLabel returns empty list", func(t *testing.T) {
		*repo = stubAgentRepo{}

		resp, err := service.FindAgents(context.Background(), "", "", []string{""}, []string{"nonexistent"}, "", "", "", "", "")

		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.Code)
		assert.False(t, repo.listCalled)
		body, ok := resp.Body.(model.AgentList)
		require.True(t, ok)
		assert.Empty(t, body.Items)
	})

	t.Run("empty source and empty sourceLabel leaves SourceIDs nil", func(t *testing.T) {
		*repo = stubAgentRepo{}

		resp, err := service.FindAgents(context.Background(), "", "", []string{""}, []string{""}, "", "", "", "", "")

		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.Code)
		require.True(t, repo.listCalled)
		assert.Nil(t, repo.capturedListOpts.SourceIDs)
	})
}
