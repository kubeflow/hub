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

	t.Run("TestSourceID_IgnoresCollidingCustomProperty", func(t *testing.T) {
		realSourceID := "agent-real-src"
		metadataSourceID := "agent-custom-src"
		agentName := realSourceID + ":colliding-agent"
		dupAgentName := realSourceID + ":dup-agent"

		_, err := repo.Save(&models.AgentImpl{
			Attributes: &models.AgentAttributes{
				Name: &agentName,
			},
			Properties: &[]dbmodels.Properties{
				{Name: "source_id", StringValue: &realSourceID},
			},
			CustomProperties: &[]dbmodels.Properties{
				{Name: "source_id", StringValue: &metadataSourceID, IsCustomProperty: true},
			},
		})
		require.NoError(t, err)

		_, err = repo.Save(&models.AgentImpl{
			Attributes: &models.AgentAttributes{
				Name: &dupAgentName,
			},
			Properties: &[]dbmodels.Properties{
				{Name: "source_id", StringValue: &realSourceID},
			},
			CustomProperties: &[]dbmodels.Properties{
				{Name: "source_id", StringValue: &realSourceID, IsCustomProperty: true},
			},
		})
		require.NoError(t, err)

		// Filtering by the custom property's source_id must not match the agent.
		result, err := repo.List(&models.AgentListOptions{SourceIDs: &[]string{metadataSourceID}})
		require.NoError(t, err)
		assert.Empty(t, result.Items)

		// Filtering by the real source_id must not return duplicate rows from the custom property.
		result, err = repo.List(&models.AgentListOptions{SourceIDs: &[]string{realSourceID}})
		require.NoError(t, err)
		seen := map[int32]int{}
		for _, item := range result.Items {
			seen[*item.GetID()]++
		}
		assert.Len(t, seen, 2)
		for id, count := range seen {
			assert.Equal(t, 1, count, "agent %d appeared %d times in source_id-filtered list", id, count)
		}

		// DeleteBySource for the custom property's value must leave the agent intact.
		require.NoError(t, repo.DeleteBySource(metadataSourceID))
		_, err = repo.GetByName(agentName)
		require.NoError(t, err, "agent of source %q was deleted by DeleteBySource(%q)", realSourceID, metadataSourceID)

		// DeleteBySource for the real source_id deletes the agents belonging to it.
		require.NoError(t, repo.DeleteBySource(realSourceID))
		_, err = repo.GetByName(agentName)
		assert.ErrorIs(t, err, ErrAgentNotFound)
	})
}
