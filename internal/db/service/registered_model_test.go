package service_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/kubeflow/hub/internal/db/models"
	"github.com/kubeflow/hub/internal/db/service"
	"github.com/kubeflow/hub/internal/platform/db/schema"
	"github.com/kubeflow/hub/internal/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisteredModelRepository(t *testing.T) {
	sharedDB, cleanup := testutils.SetupMySQLWithMigrations(t, service.DatastoreSpec())
	defer cleanup()

	// Get the actual RegisteredModel type ID from the database
	typeID := getRegisteredModelTypeID(t, sharedDB)
	repo := service.NewRegisteredModelRepository(sharedDB, typeID)

	t.Run("TestSave", func(t *testing.T) {
		// Test creating a new registered model
		registeredModel := &models.RegisteredModelImpl{
			TypeID: new(int32(typeID)),
			Attributes: &models.RegisteredModelAttributes{
				Name:       new("test-model"),
				ExternalID: new("ext-123"),
			},
			Properties: &[]models.Properties{
				{
					Name:        "description",
					StringValue: new("Test model description"),
				},
			},
			CustomProperties: &[]models.Properties{
				{
					Name:        "custom-prop",
					StringValue: new("custom-value"),
				},
			},
		}

		saved, err := repo.Save(registeredModel)
		require.NoError(t, err)
		require.NotNil(t, saved)
		require.NotNil(t, saved.GetID())
		assert.Equal(t, "test-model", *saved.GetAttributes().Name)
		assert.Equal(t, "ext-123", *saved.GetAttributes().ExternalID)

		// Test updating the same model
		registeredModel.ID = saved.GetID()
		registeredModel.GetAttributes().Name = new("updated-model")
		// Preserve CreateTimeSinceEpoch from the saved entity (simulating what OpenAPI converter would do)
		registeredModel.GetAttributes().CreateTimeSinceEpoch = saved.GetAttributes().CreateTimeSinceEpoch

		updated, err := repo.Save(registeredModel)
		require.NoError(t, err)
		require.NotNil(t, updated)
		assert.Equal(t, *saved.GetID(), *updated.GetID())
		assert.Equal(t, "updated-model", *updated.GetAttributes().Name)
	})

	t.Run("TestGetByID", func(t *testing.T) {
		// First create a model to retrieve
		registeredModel := &models.RegisteredModelImpl{
			TypeID: new(int32(typeID)),
			Attributes: &models.RegisteredModelAttributes{
				Name:       new("get-test-model"),
				ExternalID: new("get-ext-123"),
			},
		}

		saved, err := repo.Save(registeredModel)
		require.NoError(t, err)
		require.NotNil(t, saved.GetID())

		// Test retrieving by ID
		retrieved, err := repo.GetByID(*saved.GetID())
		require.NoError(t, err)
		require.NotNil(t, retrieved)
		assert.Equal(t, *saved.GetID(), *retrieved.GetID())
		assert.Equal(t, "get-test-model", *retrieved.GetAttributes().Name)
		assert.Equal(t, "get-ext-123", *retrieved.GetAttributes().ExternalID)

		// Test retrieving non-existent ID
		_, err = repo.GetByID(99999)
		assert.Error(t, err)
	})

	t.Run("TestList", func(t *testing.T) {
		// Create multiple models for listing
		testModels := []*models.RegisteredModelImpl{
			{
				TypeID: new(int32(typeID)),
				Attributes: &models.RegisteredModelAttributes{
					Name:       new("list-model-1"),
					ExternalID: new("list-ext-1"),
				},
			},
			{
				TypeID: new(int32(typeID)),
				Attributes: &models.RegisteredModelAttributes{
					Name:       new("list-model-2"),
					ExternalID: new("list-ext-2"),
				},
			},
			{
				TypeID: new(int32(typeID)),
				Attributes: &models.RegisteredModelAttributes{
					Name:       new("list-model-3"),
					ExternalID: new("list-ext-3"),
				},
			},
		}

		for _, model := range testModels {
			_, err := repo.Save(model)
			require.NoError(t, err)
		}

		// Test listing all models with basic pagination
		pageSize := int32(10)
		listOptions := models.RegisteredModelListOptions{}
		listOptions.PageSize = &pageSize

		result, err := repo.List(listOptions)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.GreaterOrEqual(t, len(result.Items), 3) // At least our 3 test models

		// Test listing by name
		listOptions = models.RegisteredModelListOptions{
			Name: new("list-model-1"),
		}
		listOptions.PageSize = &pageSize

		result, err = repo.List(listOptions)
		require.NoError(t, err)
		require.NotNil(t, result)
		if len(result.Items) > 0 {
			assert.Equal(t, 1, len(result.Items))
			assert.Equal(t, "list-model-1", *result.Items[0].GetAttributes().Name)
		}

		// Test listing by external ID
		listOptions = models.RegisteredModelListOptions{
			ExternalID: new("list-ext-2"),
		}
		listOptions.PageSize = &pageSize

		result, err = repo.List(listOptions)
		require.NoError(t, err)
		require.NotNil(t, result)
		if len(result.Items) > 0 {
			assert.Equal(t, 1, len(result.Items))
			assert.Equal(t, "list-ext-2", *result.Items[0].GetAttributes().ExternalID)
		}

		// Test ordering by ID (deterministic)
		listOptions = models.RegisteredModelListOptions{
			Pagination: models.Pagination{
				OrderBy: new("ID"),
			},
		}
		listOptions.PageSize = &pageSize

		result, err = repo.List(listOptions)
		require.NoError(t, err)
		require.NotNil(t, result)
		// Verify we get results back and they are ordered by ID
		assert.GreaterOrEqual(t, len(result.Items), 1)
		if len(result.Items) > 1 {
			// Verify ascending ID order
			firstID := *result.Items[0].GetID()
			secondID := *result.Items[1].GetID()
			assert.Less(t, firstID, secondID, "Results should be ordered by ID ascending")
		}
	})

	t.Run("TestListOrdering", func(t *testing.T) {
		// Create models sequentially with time delays to ensure deterministic ordering
		model1 := &models.RegisteredModelImpl{
			TypeID: new(int32(typeID)),
			Attributes: &models.RegisteredModelAttributes{
				Name: new("time-test-model-1"),
			},
		}
		saved1, err := repo.Save(model1)
		require.NoError(t, err)

		// Small delay to ensure different timestamps
		time.Sleep(10 * time.Millisecond)

		model2 := &models.RegisteredModelImpl{
			TypeID: new(int32(typeID)),
			Attributes: &models.RegisteredModelAttributes{
				Name: new("time-test-model-2"),
			},
		}
		saved2, err := repo.Save(model2)
		require.NoError(t, err)

		// Test ordering by CREATE_TIME
		pageSize := int32(10)
		listOptions := models.RegisteredModelListOptions{
			Pagination: models.Pagination{
				OrderBy: new("CREATE_TIME"),
			},
		}
		listOptions.PageSize = &pageSize

		result, err := repo.List(listOptions)
		require.NoError(t, err)
		require.NotNil(t, result)

		// Find our test models in the results
		var foundModel1, foundModel2 models.RegisteredModel
		var index1, index2 = -1, -1

		for i, item := range result.Items {
			if *item.GetID() == *saved1.GetID() {
				foundModel1 = item
				index1 = i
			}
			if *item.GetID() == *saved2.GetID() {
				foundModel2 = item
				index2 = i
			}
		}

		// Verify both models were found and model1 comes before model2 (ascending order)
		require.NotEqual(t, -1, index1, "Model 1 should be found in results")
		require.NotEqual(t, -1, index2, "Model 2 should be found in results")
		assert.Less(t, index1, index2, "Model 1 should come before Model 2 when ordered by CREATE_TIME")
		assert.Less(t, *foundModel1.GetAttributes().CreateTimeSinceEpoch, *foundModel2.GetAttributes().CreateTimeSinceEpoch, "Model 1 should have earlier create time")
	})

	t.Run("TestSaveWithProperties", func(t *testing.T) {
		registeredModel := &models.RegisteredModelImpl{
			TypeID: new(int32(typeID)),
			Attributes: &models.RegisteredModelAttributes{
				Name: new("props-test-model"),
			},
			Properties: &[]models.Properties{
				{
					Name:        "description",
					StringValue: new("Model with properties"),
				},
				{
					Name:     "version",
					IntValue: new(int32(1)),
				},
			},
			CustomProperties: &[]models.Properties{
				{
					Name:        "team",
					StringValue: new("ml-team"),
				},
				{
					Name:     "priority",
					IntValue: new(int32(5)),
				},
			},
		}

		saved, err := repo.Save(registeredModel)
		require.NoError(t, err)
		require.NotNil(t, saved)

		// Verify properties were saved
		retrieved, err := repo.GetByID(*saved.GetID())
		require.NoError(t, err)

		assert.NotNil(t, retrieved.GetProperties())
		assert.Len(t, *retrieved.GetProperties(), 2)

		assert.NotNil(t, retrieved.GetCustomProperties())
		assert.Len(t, *retrieved.GetCustomProperties(), 2)
	})

	t.Run("TestCustomPropertyTypeChange", func(t *testing.T) {
		// Create a model with an int custom property
		registeredModel := &models.RegisteredModelImpl{
			TypeID: new(int32(typeID)),
			Attributes: &models.RegisteredModelAttributes{
				Name: new("type-change-model"),
			},
			CustomProperties: &[]models.Properties{
				{
					Name:     "score",
					IntValue: new(int32(42)),
				},
			},
		}

		saved, err := repo.Save(registeredModel)
		require.NoError(t, err)
		require.NotNil(t, saved)

		// Verify the int value was saved
		retrieved, err := repo.GetByID(*saved.GetID())
		require.NoError(t, err)
		require.NotNil(t, retrieved.GetCustomProperties())
		require.Len(t, *retrieved.GetCustomProperties(), 1)
		scoreProp := (*retrieved.GetCustomProperties())[0]
		require.NotNil(t, scoreProp.IntValue)
		assert.Equal(t, int32(42), *scoreProp.IntValue)
		assert.Nil(t, scoreProp.DoubleValue)

		// Update the same property to a double value
		registeredModel.ID = saved.GetID()
		registeredModel.GetAttributes().CreateTimeSinceEpoch = saved.GetAttributes().CreateTimeSinceEpoch
		registeredModel.CustomProperties = &[]models.Properties{
			{
				Name:        "score",
				DoubleValue: new(3.14),
			},
		}

		updated, err := repo.Save(registeredModel)
		require.NoError(t, err)
		require.NotNil(t, updated)

		// Retrieve and verify through the repository
		retrieved, err = repo.GetByID(*updated.GetID())
		require.NoError(t, err)
		require.NotNil(t, retrieved.GetCustomProperties())
		require.Len(t, *retrieved.GetCustomProperties(), 1)
		scoreProp = (*retrieved.GetCustomProperties())[0]
		assert.NotNil(t, scoreProp.DoubleValue, "double_value should be set after type change")
		assert.Equal(t, 3.14, *scoreProp.DoubleValue)
		assert.Nil(t, scoreProp.IntValue, "int_value should be cleared after type change to double")

		// Also verify directly in the database to rule out mapper masking
		var dbProp schema.ContextProperty
		err = sharedDB.Where("context_id = ? AND name = ? AND is_custom_property = ?",
			*updated.GetID(), "score", true).First(&dbProp).Error
		require.NoError(t, err)
		assert.NotNil(t, dbProp.DoubleValue, "DB double_value column should be set")
		assert.Equal(t, 3.14, *dbProp.DoubleValue)
		assert.Nil(t, dbProp.IntValue, "DB int_value column should be NULL after type change")
	})

	t.Run("TestSameNameRegularAndCustomProperty", func(t *testing.T) {
		// Regression test: a model with the same property name as both a regular and custom property
		// must be updatable without triggering a unique_violation (PostgreSQL error 23505).
		// The bug was that GORM's Model(&existingProp).Select("*").Updates(prop) omitted
		// is_custom_property=false from the WHERE clause (zero-value bool), causing the UPDATE
		// to match both rows and try to set both to is_custom_property=false.
		registeredModel := &models.RegisteredModelImpl{
			TypeID: new(int32(typeID)),
			Attributes: &models.RegisteredModelAttributes{
				Name: new("same-name-prop-model"),
			},
			Properties: &[]models.Properties{
				{Name: "score", StringValue: new("good")},
			},
			CustomProperties: &[]models.Properties{
				{Name: "score", DoubleValue: new(0.95)},
			},
		}

		saved, err := repo.Save(registeredModel)
		require.NoError(t, err)

		// Update the model — this is where the bug triggered
		registeredModel.ID = saved.GetID()
		registeredModel.GetAttributes().CreateTimeSinceEpoch = saved.GetAttributes().CreateTimeSinceEpoch
		registeredModel.Properties = &[]models.Properties{
			{Name: "score", StringValue: new("excellent")},
		}
		registeredModel.CustomProperties = &[]models.Properties{
			{Name: "score", DoubleValue: new(0.99)},
		}

		updated, err := repo.Save(registeredModel)
		require.NoError(t, err, "updating a model with same-name regular and custom property must not error")

		retrieved, err := repo.GetByID(*updated.GetID())
		require.NoError(t, err)

		require.NotNil(t, retrieved.GetProperties())
		require.Len(t, *retrieved.GetProperties(), 1)
		assert.Equal(t, "excellent", *(*retrieved.GetProperties())[0].StringValue)

		require.NotNil(t, retrieved.GetCustomProperties())
		require.Len(t, *retrieved.GetCustomProperties(), 1)
		assert.Equal(t, 0.99, *(*retrieved.GetCustomProperties())[0].DoubleValue)
	})

	t.Run("TestListLoadsPropertiesInOneQuery", func(t *testing.T) {
		for i := range 3 {
			name := fmt.Sprintf("batched-model-%d", i)
			_, err := repo.Save(&models.RegisteredModelImpl{
				TypeID:           new(int32(typeID)),
				Attributes:       &models.RegisteredModelAttributes{Name: new(name)},
				CustomProperties: &[]models.Properties{{Name: "batched-owner", StringValue: new(name)}},
			})
			require.NoError(t, err)
		}

		propertyQueries := testutils.CountQueries(t, sharedDB, schema.TableNameContextProperty)

		result, err := repo.List(models.RegisteredModelListOptions{})
		require.NoError(t, err)
		assert.Equal(t, 1, *propertyQueries, "property queries must not grow with the number of models")

		found := 0
		for _, model := range result.Items {
			for _, prop := range *model.GetCustomProperties() {
				if prop.Name == "batched-owner" {
					assert.Equal(t, *model.GetAttributes().Name, *prop.StringValue)
					found++
				}
			}
		}
		assert.Equal(t, 3, found)
	})
}
