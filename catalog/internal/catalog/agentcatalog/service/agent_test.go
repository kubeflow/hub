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

	t.Run("TestList_OrderByName", func(t *testing.T) {
		sourceIDs := []string{"a-source", "b-source"}
		for _, agent := range []struct{ source, name string }{
			{"a-source", "writer"}, {"a-source", "coder"}, {"b-source", "tester"}, {"b-source", "analyst"},
		} {
			_, err := repo.Save(&models.AgentImpl{
				Attributes: &models.AgentAttributes{Name: new(agent.source + ":" + agent.name)},
				Properties: &[]dbmodels.Properties{{Name: "source_id", StringValue: &agent.source}},
			})
			require.NoError(t, err)
		}

		for sortOrder, want := range map[string][]string{
			"ASC":  {"b-source:analyst", "a-source:coder", "b-source:tester", "a-source:writer"},
			"DESC": {"a-source:writer", "b-source:tester", "a-source:coder", "b-source:analyst"},
		} {
			// One agent per page, so that the page tokens are used too.
			var got []string
			nextPageToken := ""
			for {
				page, err := repo.List(&models.AgentListOptions{
					SourceIDs: &sourceIDs,
					Pagination: dbmodels.Pagination{
						PageSize: new(int32(1)), OrderBy: new("NAME"), SortOrder: &sortOrder, NextPageToken: &nextPageToken,
					},
				})
				require.NoError(t, err)
				for _, agent := range page.Items {
					got = append(got, *agent.GetAttributes().Name)
				}
				if page.NextPageToken == "" || len(got) > len(want) {
					break
				}
				nextPageToken = page.NextPageToken
			}
			assert.Equal(t, want, got, sortOrder)
		}
	})
}
