package service

import (
	"testing"

	"github.com/kubeflow/hub/catalog/internal/catalog/agentcatalog/models"
	dbmodels "github.com/kubeflow/hub/internal/platform/db/entity"
	"github.com/kubeflow/hub/internal/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentRepository(t *testing.T) {
	sharedDB, cleanup := testutils.SetupPostgresWithMigrations(t, testDatastoreSpec())
	defer cleanup()

	typeID := getAgentTypeID(t, sharedDB)
	repo := NewAgentRepository(sharedDB, typeID)

	t.Run("TestList_FilterQueryByName", func(t *testing.T) {
		for _, name := range []string{"query-source:research-agent", "query-source:research_agent", "query-source:deep-research-agent"} {
			_, err := repo.Save(&models.AgentImpl{
				Attributes: &models.AgentAttributes{Name: &name},
				Properties: &[]dbmodels.Properties{dbmodels.NewStringProperty("source_id", "query-source", false)},
			})
			require.NoError(t, err)
		}

		for filterQuery, expected := range map[string][]string{
			`name = "research-agent"`:                {"query-source:research-agent"},
			`name = "research_agent"`:                {"query-source:research_agent"},
			`name = "query-source"`:                  {},
			`name LIKE "research%"`:                  {"query-source:research-agent", "query-source:research_agent"},
			`name LIKE "%research-agent"`:            {"query-source:research-agent", "query-source:deep-research-agent"},
			`name = "deep-research-agent" OR id = 0`: {"query-source:deep-research-agent"},
		} {
			t.Run(filterQuery, func(t *testing.T) {
				result, err := repo.List(&models.AgentListOptions{FilterQuery: &filterQuery})
				require.NoError(t, err)
				names := []string{}
				for _, item := range result.Items {
					names = append(names, *item.GetAttributes().Name)
				}
				assert.ElementsMatch(t, expected, names)
			})
		}
	})

	t.Run("TestList_FilterByName", func(t *testing.T) {
		// Create agents with source-prefixed names (as the loader does: sourceID:agentName)
		agents := []struct {
			contextName string
			framework   string
		}{
			{"test-source:langgraph-react-agent", "langgraph"},
			{"test-source:langgraph-agentic-rag", "langgraph"},
			{"test-source:crewai-websearch-agent", "crewai"},
		}

		for _, agent := range agents {
			_, err := repo.Save(&models.AgentImpl{
				Attributes: &models.AgentAttributes{
					Name: &agent.contextName,
				},
				Properties: &[]dbmodels.Properties{
					{
						Name:        "source_id",
						StringValue: new("test-source"),
					},
					{
						Name:        "framework",
						StringValue: &agent.framework,
					},
				},
			})
			require.NoError(t, err)
		}

		// Filter by name with wildcard — should match via %:pattern
		nameFilter := "langgraph%"
		result, err := repo.List(&models.AgentListOptions{
			Name: &nameFilter,
		})
		require.NoError(t, err)
		assert.Equal(t, 2, len(result.Items), "Expected 2 langgraph agents")
		for _, item := range result.Items {
			assert.Contains(t, *item.GetAttributes().Name, "langgraph")
		}

		// Exact name match
		exactFilter := "crewai-websearch-agent"
		exactResult, err := repo.List(&models.AgentListOptions{
			Name: &exactFilter,
		})
		require.NoError(t, err)
		assert.Equal(t, 1, len(exactResult.Items), "Expected 1 crewai agent")

		// No match
		noMatchFilter := "nonexistent%"
		noMatchResult, err := repo.List(&models.AgentListOptions{
			Name: &noMatchFilter,
		})
		require.NoError(t, err)
		assert.Equal(t, 0, len(noMatchResult.Items), "Expected 0 agents for nonexistent name")
	})
}
