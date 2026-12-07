package v1alpha1

import (
	"context"
	"net/http"
	"testing"

	"github.com/kubeflow/hub/catalog/internal/catalog/agentcatalog"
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
}
