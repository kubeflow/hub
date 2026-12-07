package v1

import (
	"context"
	"net/http"
	"testing"

	"github.com/kubeflow/hub/catalog/internal/catalog/agentcatalog"
	model "github.com/kubeflow/hub/catalog/pkg/openapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindAgentsRejectsSourceAndSourceLabelTogether(t *testing.T) {
	service := NewAgentCatalogServiceAPIService(nil, nil)

	resp, err := service.FindAgents(context.Background(), "", "", []string{"src-a"}, []string{"official"}, "", "", "", "", "")

	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.Code)
	assert.Contains(t, err.Error(), "source and sourceLabel cannot be used together")
}

// An empty source query parameter (?source=) must not mask sourceLabel.
func TestFindAgentsEmptySourceDoesNotIgnoreSourceLabel(t *testing.T) {
	service := NewAgentCatalogServiceAPIService(nil, agentcatalog.NewAgentSourceCollection())

	resp, err := service.FindAgents(context.Background(), "", "", []string{""}, []string{"no-such-label"}, "", "", "", "", "")

	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.Code)
	list, ok := resp.Body.(model.AgentList)
	require.True(t, ok)
	assert.Empty(t, list.Items)
}

func TestFindAgentsEmptySourceAndSourceLabelAreNotConflicting(t *testing.T) {
	service := NewAgentCatalogServiceAPIService(nil, nil)

	// Both empty: no conflict error. Cleanup must run before the conflict check.
	// A nil provider is never reached when the order-by check fails first.
	resp, err := service.FindAgents(context.Background(), "", "", []string{""}, []string{""}, "", "", "bogus", "", "")

	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.Code)
	assert.NotContains(t, err.Error(), "cannot be used together")
}
