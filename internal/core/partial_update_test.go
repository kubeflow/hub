package core_test

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/kubeflow/hub/internal/core"
	"github.com/kubeflow/hub/pkg/api"
	"github.com/kubeflow/hub/pkg/openapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPartialUpdateBehavior verifies that partial updates only modify provided fields
func TestPartialUpdateBehavior(t *testing.T) {
	service, cleanup := SetupModelRegistryService(t)
	defer cleanup()

	t.Run("Experiment partial update preserves existing fields", func(t *testing.T) {
		testExperimentPartialUpdate(t, service)
	})

	t.Run("RegisteredModel partial update preserves existing fields", func(t *testing.T) {
		testRegisteredModelPartialUpdate(t, service)
	})

	t.Run("ModelVersion partial update preserves existing fields", func(t *testing.T) {
		testModelVersionPartialUpdate(t, service)
	})

	t.Run("Artifact partial update preserves existing fields", func(t *testing.T) {
		testArtifactPartialUpdate(t, service)
	})
}

func testExperimentPartialUpdate(t *testing.T, service *core.ModelRegistryService) {
	// Create experiment with all fields populated
	experiment := &openapi.Experiment{
		Name:        "test-partial-experiment",
		Description: new("Original description"),
		Owner:       new("original-owner"),
		ExternalId:  new("original-ext-id"),
		State:       (*openapi.ExperimentState)(new(string(openapi.EXPERIMENTSTATE_LIVE))),
		CustomProperties: map[string]openapi.MetadataValue{
			"team": {
				MetadataStringValue: &openapi.MetadataStringValue{
					StringValue:  "data-science",
					MetadataType: "MetadataStringValue",
				},
			},
			"priority": {
				MetadataStringValue: &openapi.MetadataStringValue{
					StringValue:  "high",
					MetadataType: "MetadataStringValue",
				},
			},
		},
	}

	created, err := service.UpsertExperiment(experiment)
	require.NoError(t, err)

	t.Run("update only description - preserves all other fields", func(t *testing.T) {
		// Update only description
		partialUpdate := &openapi.Experiment{
			Id:          created.Id,
			Description: new("Updated description only"),
		}

		updated, err := service.UpsertExperiment(partialUpdate)
		require.NoError(t, err)

		// Verify only description changed
		assert.Equal(t, "Updated description only", *updated.Description)

		// Verify all other fields preserved
		assert.Equal(t, "original-owner", *updated.Owner, "Owner should be preserved")
		assert.Equal(t, "original-ext-id", *updated.ExternalId, "ExternalId should be preserved")
		assert.Equal(t, openapi.EXPERIMENTSTATE_LIVE, *updated.State, "State should be preserved")

		// Verify custom properties preserved
		assert.Contains(t, updated.CustomProperties, "team", "Custom property 'team' should be preserved")
		assert.Contains(t, updated.CustomProperties, "priority", "Custom property 'priority' should be preserved")
		assert.Equal(t, "data-science", updated.CustomProperties["team"].MetadataStringValue.GetStringValue())
		assert.Equal(t, "high", updated.CustomProperties["priority"].MetadataStringValue.GetStringValue())
	})

	t.Run("update only custom properties - preserves all other fields", func(t *testing.T) {
		// Update only custom properties
		partialUpdate := &openapi.Experiment{
			Id: created.Id,
			CustomProperties: map[string]openapi.MetadataValue{
				"environment": {
					MetadataStringValue: &openapi.MetadataStringValue{
						StringValue:  "production",
						MetadataType: "MetadataStringValue",
					},
				},
			},
		}

		updated, err := service.UpsertExperiment(partialUpdate)
		require.NoError(t, err)

		// Verify custom properties completely replaced (this is expected behavior for maps)
		assert.Contains(t, updated.CustomProperties, "environment")
		assert.Equal(t, "production", updated.CustomProperties["environment"].MetadataStringValue.GetStringValue())

		// For complete replacement of CustomProperties map, previous properties should be gone
		// This is the expected behavior when you provide a CustomProperties field

		// Verify all other fields preserved
		assert.Equal(t, "Updated description only", *updated.Description, "Description should be preserved from previous update")
		assert.Equal(t, "original-owner", *updated.Owner, "Owner should be preserved")
		assert.Equal(t, "original-ext-id", *updated.ExternalId, "ExternalId should be preserved")
	})

	t.Run("nil/empty fields are ignored", func(t *testing.T) {
		// Update with some nil fields - they should be ignored
		partialUpdate := &openapi.Experiment{
			Id:          created.Id,
			Owner:       new("new-owner"),
			Description: nil, // This should be ignored
			ExternalId:  nil, // This should be ignored
		}

		updated, err := service.UpsertExperiment(partialUpdate)
		require.NoError(t, err)

		// Verify only non-nil fields updated
		assert.Equal(t, "new-owner", *updated.Owner, "Owner should be updated")

		// Verify nil fields were ignored (preserved from previous state)
		assert.Equal(t, "Updated description only", *updated.Description, "Description should be preserved (nil ignored)")
		assert.Equal(t, "original-ext-id", *updated.ExternalId, "ExternalId should be preserved (nil ignored)")
	})
}

func testRegisteredModelPartialUpdate(t *testing.T, service *core.ModelRegistryService) {
	// Create registered model with all fields
	model := &openapi.RegisteredModel{
		Name:        "test-partial-model",
		Description: new("Original model description"),
		Owner:       new("original-model-owner"),
		ExternalId:  new("original-model-ext-id"),
		State:       (*openapi.RegisteredModelState)(new(string(openapi.REGISTEREDMODELSTATE_LIVE))),
		CustomProperties: map[string]openapi.MetadataValue{
			"framework": {
				MetadataStringValue: &openapi.MetadataStringValue{
					StringValue:  "tensorflow",
					MetadataType: "MetadataStringValue",
				},
			},
		},
	}

	created, err := service.UpsertRegisteredModel(model)
	require.NoError(t, err)

	// Test partial update - only description
	partialUpdate := &openapi.RegisteredModel{
		Id:          created.Id,
		Description: new("Updated model description"),
	}

	updated, err := service.UpsertRegisteredModel(partialUpdate)
	require.NoError(t, err)

	// Verify only description changed
	assert.Equal(t, "Updated model description", *updated.Description)

	// Verify all other fields preserved
	assert.Equal(t, "original-model-owner", *updated.Owner, "Owner should be preserved")
	assert.Equal(t, "original-model-ext-id", *updated.ExternalId, "ExternalId should be preserved")
	assert.Equal(t, openapi.REGISTEREDMODELSTATE_LIVE, *updated.State, "State should be preserved")
	assert.Contains(t, updated.CustomProperties, "framework", "CustomProperties should be preserved")
}

func testModelVersionPartialUpdate(t *testing.T, service *core.ModelRegistryService) {
	// Create parent registered model
	rm := &openapi.RegisteredModel{Name: "test-mv-partial-parent"}
	createdRM, err := service.UpsertRegisteredModel(rm)
	require.NoError(t, err)

	// Create model version with all fields
	mv := &openapi.ModelVersion{
		Name:        "v1.0",
		Description: new("Original version description"),
		Author:      new("original-author"),
		ExternalId:  new("original-mv-ext-id"),
		State:       (*openapi.ModelVersionState)(new(string(openapi.MODELVERSIONSTATE_LIVE))),
		CustomProperties: map[string]openapi.MetadataValue{
			"accuracy": {
				MetadataDoubleValue: &openapi.MetadataDoubleValue{
					DoubleValue:  0.95,
					MetadataType: "MetadataDoubleValue",
				},
			},
		},
	}

	created, err := service.UpsertModelVersion(mv, createdRM.Id)
	require.NoError(t, err)

	// Test partial update - only author
	partialUpdate := &openapi.ModelVersion{
		Id:     created.Id,
		Author: new("updated-author"),
	}

	updated, err := service.UpsertModelVersion(partialUpdate, nil)
	require.NoError(t, err)

	// Verify only author changed
	assert.Equal(t, "updated-author", *updated.Author)

	// Verify all other fields preserved
	assert.Equal(t, "Original version description", *updated.Description, "Description should be preserved")
	assert.Equal(t, "original-mv-ext-id", *updated.ExternalId, "ExternalId should be preserved")
	assert.Equal(t, openapi.MODELVERSIONSTATE_LIVE, *updated.State, "State should be preserved")
	assert.Contains(t, updated.CustomProperties, "accuracy", "CustomProperties should be preserved")
}

func testArtifactPartialUpdate(t *testing.T, service *core.ModelRegistryService) {
	// Create model artifact with all fields
	artifact := &openapi.Artifact{
		ModelArtifact: &openapi.ModelArtifact{
			Name:        new("test-partial-artifact"),
			Description: new("Original artifact description"),
			Uri:         new("s3://original/path"),
			ExternalId:  new("original-artifact-ext-id"),
			State:       (*openapi.ArtifactState)(new(string(openapi.ARTIFACTSTATE_LIVE))),
			CustomProperties: map[string]openapi.MetadataValue{
				"size": {
					MetadataIntValue: &openapi.MetadataIntValue{
						IntValue:     "1024",
						MetadataType: "MetadataIntValue",
					},
				},
			},
		},
	}

	created, err := service.UpsertArtifact(artifact)
	require.NoError(t, err)

	// Test partial update - only URI
	partialUpdate := &openapi.Artifact{
		ModelArtifact: &openapi.ModelArtifact{
			Id:  created.ModelArtifact.Id,
			Uri: new("s3://updated/path"),
		},
	}

	updated, err := service.UpsertArtifact(partialUpdate)
	require.NoError(t, err)

	// Verify only URI changed
	assert.Equal(t, "s3://updated/path", *updated.ModelArtifact.Uri)

	// Verify all other fields preserved
	assert.Equal(t, "Original artifact description", *updated.ModelArtifact.Description, "Description should be preserved")
	assert.Equal(t, "original-artifact-ext-id", *updated.ModelArtifact.ExternalId, "ExternalId should be preserved")
	assert.Equal(t, openapi.ARTIFACTSTATE_LIVE, *updated.ModelArtifact.State, "State should be preserved")
	assert.Contains(t, updated.ModelArtifact.CustomProperties, "size", "CustomProperties should be preserved")
	assert.Equal(t, "1024", updated.ModelArtifact.CustomProperties["size"].MetadataIntValue.GetIntValue())
}

// TestEmptyStringVsNilBehavior verifies the difference between empty strings and nil pointers
func TestEmptyStringVsNilBehavior(t *testing.T) {
	service, cleanup := SetupModelRegistryService(t)
	defer cleanup()

	// Create experiment with description
	experiment := &openapi.Experiment{
		Name:        "test-empty-vs-nil",
		Description: new("Original description"),
		Owner:       new("original-owner"),
	}

	created, err := service.UpsertExperiment(experiment)
	require.NoError(t, err)

	t.Run("nil description field is ignored", func(t *testing.T) {
		// Update with nil description - should be ignored
		updateWithNil := &openapi.Experiment{
			Id:          created.Id,
			Description: nil, // This should be ignored
			Owner:       new("updated-owner"),
		}

		updated, err := service.UpsertExperiment(updateWithNil)
		require.NoError(t, err)

		assert.Equal(t, "Original description", *updated.Description, "Nil description should be ignored")
		assert.Equal(t, "updated-owner", *updated.Owner, "Owner should be updated")
	})

	t.Run("empty string description field updates to empty", func(t *testing.T) {
		// Update with empty string - should actually update to empty
		updateWithEmpty := &openapi.Experiment{
			Id:          created.Id,
			Description: new(""), // This should update to empty string
		}

		updated, err := service.UpsertExperiment(updateWithEmpty)
		require.NoError(t, err)

		assert.Equal(t, "", *updated.Description, "Empty string should update the field")
		assert.Equal(t, "updated-owner", *updated.Owner, "Owner should be preserved")
	})
}

func TestExperimentRunArtifactUpdateCustomProperties(t *testing.T) {
	service, cleanup := SetupModelRegistryService(t)
	defer cleanup()

	experiment, err := service.UpsertExperiment(&openapi.Experiment{Name: "custom-props-experiment"})
	require.NoError(t, err)
	run, err := service.UpsertExperimentRun(&openapi.ExperimentRun{Name: new("custom-props-run")}, experiment.Id)
	require.NoError(t, err)

	stringProps := func(key string) map[string]openapi.MetadataValue {
		return map[string]openapi.MetadataValue{
			key: {MetadataStringValue: &openapi.MetadataStringValue{StringValue: "v", MetadataType: "MetadataStringValue"}},
		}
	}
	keys := func(props map[string]openapi.MetadataValue) []string {
		return slices.Sorted(maps.Keys(props))
	}

	testCases := []struct {
		name       string
		upsertByID bool // false logs again under the same name, without an id
		artifact   func(id, name *string, props map[string]openapi.MetadataValue) *openapi.Artifact
		props      func(a *openapi.Artifact) map[string]openapi.MetadataValue
	}{
		{
			name:       "model artifact by id",
			upsertByID: true,
			artifact: func(id, name *string, props map[string]openapi.MetadataValue) *openapi.Artifact {
				return &openapi.Artifact{ModelArtifact: &openapi.ModelArtifact{Id: id, Name: name, CustomProperties: props}}
			},
			props: func(a *openapi.Artifact) map[string]openapi.MetadataValue { return a.ModelArtifact.CustomProperties },
		},
		{
			name:       "doc artifact by id",
			upsertByID: true,
			artifact: func(id, name *string, props map[string]openapi.MetadataValue) *openapi.Artifact {
				return &openapi.Artifact{DocArtifact: &openapi.DocArtifact{Id: id, Name: name, CustomProperties: props}}
			},
			props: func(a *openapi.Artifact) map[string]openapi.MetadataValue { return a.DocArtifact.CustomProperties },
		},
		{
			name:       "dataset by id",
			upsertByID: true,
			artifact: func(id, name *string, props map[string]openapi.MetadataValue) *openapi.Artifact {
				return &openapi.Artifact{DataSet: &openapi.DataSet{Id: id, Name: name, CustomProperties: props}}
			},
			props: func(a *openapi.Artifact) map[string]openapi.MetadataValue { return a.DataSet.CustomProperties },
		},
		{
			name:       "metric by id",
			upsertByID: true,
			artifact: func(id, name *string, props map[string]openapi.MetadataValue) *openapi.Artifact {
				return &openapi.Artifact{Metric: &openapi.Metric{Id: id, Name: name, Value: new(0.5), CustomProperties: props}}
			},
			props: func(a *openapi.Artifact) map[string]openapi.MetadataValue { return a.Metric.CustomProperties },
		},
		{
			name: "metric by name",
			artifact: func(id, name *string, props map[string]openapi.MetadataValue) *openapi.Artifact {
				return &openapi.Artifact{Metric: &openapi.Metric{Name: name, Value: new(0.5), CustomProperties: props}}
			},
			props: func(a *openapi.Artifact) map[string]openapi.MetadataValue { return a.Metric.CustomProperties },
		},
		{
			name:       "parameter by id",
			upsertByID: true,
			artifact: func(id, name *string, props map[string]openapi.MetadataValue) *openapi.Artifact {
				return &openapi.Artifact{Parameter: &openapi.Parameter{Id: id, Name: name, CustomProperties: props}}
			},
			props: func(a *openapi.Artifact) map[string]openapi.MetadataValue { return a.Parameter.CustomProperties },
		},
		{
			name: "parameter by name",
			artifact: func(id, name *string, props map[string]openapi.MetadataValue) *openapi.Artifact {
				return &openapi.Artifact{Parameter: &openapi.Parameter{Name: name, CustomProperties: props}}
			},
			props: func(a *openapi.Artifact) map[string]openapi.MetadataValue { return a.Parameter.CustomProperties },
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			name := "custom-props " + tc.name
			created, err := service.UpsertExperimentRunArtifact(tc.artifact(nil, &name, stringProps("framework")), *run.Id)
			require.NoError(t, err)

			var artifactID *string
			switch {
			case created.ModelArtifact != nil:
				artifactID = created.ModelArtifact.Id
			case created.DocArtifact != nil:
				artifactID = created.DocArtifact.Id
			case created.DataSet != nil:
				artifactID = created.DataSet.Id
			case created.Metric != nil:
				artifactID = created.Metric.Id
			case created.Parameter != nil:
				artifactID = created.Parameter.Id
			}
			require.NotNil(t, artifactID)
			var id *string
			if tc.upsertByID {
				id = artifactID
			}
			upsert := func(props map[string]openapi.MetadataValue) []string {
				_, err := service.UpsertExperimentRunArtifact(tc.artifact(id, &name, props), *run.Id)
				require.NoError(t, err)
				stored, err := service.GetArtifactById(*artifactID)
				require.NoError(t, err)
				// the run link is read back as fields, not as custom properties
				raw, err := json.Marshal(stored)
				require.NoError(t, err)
				assert.Contains(t, string(raw), `"experimentRunId":"`+*run.Id+`"`)
				return keys(tc.props(stored))
			}

			assert.Equal(t, []string{"framework"}, upsert(nil), "omitted customProperties keep the stored ones")
			assert.Equal(t, []string{"other"}, upsert(stringProps("other")), "given customProperties replace")
			assert.Empty(t, upsert(map[string]openapi.MetadataValue{}), "an empty map clears")
		})
	}

	t.Run("update through a model version keeps the stored properties", func(t *testing.T) {
		model, err := service.UpsertRegisteredModel(&openapi.RegisteredModel{Name: "custom-props-model"})
		require.NoError(t, err)
		version, err := service.UpsertModelVersion(&openapi.ModelVersion{Name: "v1"}, model.Id)
		require.NoError(t, err)

		created, err := service.UpsertModelVersionArtifact(&openapi.Artifact{DocArtifact: &openapi.DocArtifact{CustomProperties: stringProps("framework")}}, *version.Id)
		require.NoError(t, err)
		updated, err := service.UpsertModelVersionArtifact(&openapi.Artifact{DocArtifact: &openapi.DocArtifact{Id: created.DocArtifact.Id}}, *version.Id)
		require.NoError(t, err)

		assert.Equal(t, []string{"framework"}, keys(updated.DocArtifact.CustomProperties))
	})

	t.Run("metric history keeps the preserved properties", func(t *testing.T) {
		metric := func(props map[string]openapi.MetadataValue) *openapi.Artifact {
			return &openapi.Artifact{Metric: &openapi.Metric{Name: new("history-metric"), Value: new(0.5), CustomProperties: props}}
		}
		_, err := service.UpsertExperimentRunArtifact(metric(stringProps("framework")), *run.Id)
		require.NoError(t, err)
		time.Sleep(2 * time.Millisecond) // history names carry the update time in milliseconds
		_, err = service.UpsertExperimentRunArtifact(metric(nil), *run.Id)
		require.NoError(t, err)

		history, err := service.GetExperimentRunMetricHistory(new("history-metric"), nil, api.ListOptions{}, run.Id)
		require.NoError(t, err)
		require.Len(t, history.Items, 2)
		for _, item := range history.Items {
			assert.Equal(t, []string{"framework"}, keys(item.CustomProperties))
			assert.Equal(t, *run.Id, item.GetExperimentRunId())
		}
	})
}
