package service_test

import (
	"fmt"
	"testing"

	"github.com/kubeflow/hub/internal/db/models"
	"github.com/kubeflow/hub/internal/db/service"
	"github.com/kubeflow/hub/internal/platform/db/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// countStatements returns a counter that grows with each statement on the given table.
func countStatements(t *testing.T, db *gorm.DB, table string) *int {
	t.Helper()

	count := new(int)
	record := func(tx *gorm.DB) {
		if tx.Statement.Table == table {
			*count++
		}
	}
	name := "count_statements_" + table
	require.NoError(t, db.Callback().Query().After("gorm:query").Register(name, record))
	require.NoError(t, db.Callback().Create().After("gorm:create").Register(name, record))
	require.NoError(t, db.Callback().Update().After("gorm:update").Register(name, record))
	require.NoError(t, db.Callback().Delete().After("gorm:delete").Register(name, record))

	return count
}

func stringValues(properties *[]models.Properties) map[string]string {
	values := map[string]string{}
	for _, prop := range *properties {
		values[prop.Name] = *prop.StringValue
	}
	return values
}

func TestSaveProperties(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	typeID := getRegisteredModelTypeID(t, db)
	repo := service.NewRegisteredModelRepository(db, typeID)

	save := func(id *int32, name string, properties, customProperties []models.Properties) models.RegisteredModel {
		saved, err := repo.Save(&models.RegisteredModelImpl{
			ID:               id,
			TypeID:           new(typeID),
			Attributes:       &models.RegisteredModelAttributes{Name: &name},
			Properties:       &properties,
			CustomProperties: &customProperties,
		})
		require.NoError(t, err)
		return saved
	}
	manyProperties := func(count int) []models.Properties {
		properties := make([]models.Properties, count)
		for i := range properties {
			properties[i] = models.Properties{Name: fmt.Sprintf("key-%d", i), StringValue: new(fmt.Sprintf("value-%d", i)), IsCustomProperty: true}
		}
		return properties
	}

	t.Run("the number of statements does not grow with the number of properties", func(t *testing.T) {
		statements := countStatements(t, db, schema.TableNameContextProperty)

		created := save(nil, "statement-count", nil, manyProperties(20))
		assert.Equal(t, 2, *statements, "create: insert the properties, read them back")
		assert.Len(t, *created.GetCustomProperties(), 20)

		*statements = 0
		save(created.GetID(), "statement-count", nil, manyProperties(20))
		assert.Equal(t, 2, *statements, "update without a change: compare with the stored properties, read them back")

		*statements = 0
		changed := manyProperties(15)
		changed[3].StringValue = new("changed")
		changed = append(changed, models.Properties{Name: "added", StringValue: new("new"), IsCustomProperty: true})
		updated := save(created.GetID(), "statement-count", nil, changed)
		assert.Equal(t, 4, *statements, "update: also delete the missing properties and write the others")

		values := stringValues(updated.GetCustomProperties())
		assert.Len(t, values, 16)
		assert.Equal(t, "changed", values["key-3"])
		assert.Equal(t, "value-4", values["key-4"])
		assert.Equal(t, "new", values["added"])
		assert.NotContains(t, values, "key-15")
	})

	t.Run("more properties than a statement can hold", func(t *testing.T) {
		created := save(nil, "many-properties", nil, manyProperties(8000))
		assert.Len(t, *created.GetCustomProperties(), 8000)
	})

	t.Run("a custom property can have the name of a built-in one", func(t *testing.T) {
		created := save(nil, "same-name",
			[]models.Properties{{Name: "description", StringValue: new("built-in")}},
			[]models.Properties{{Name: "description", StringValue: new("custom"), IsCustomProperty: true}})

		updated := save(created.GetID(), "same-name",
			[]models.Properties{{Name: "description", StringValue: new("built-in, changed")}},
			[]models.Properties{{Name: "description", StringValue: new("custom"), IsCustomProperty: true}})
		assert.Equal(t, "built-in, changed", stringValues(updated.GetProperties())["description"])
		assert.Equal(t, "custom", stringValues(updated.GetCustomProperties())["description"])
	})

	t.Run("the last value of a repeated property wins", func(t *testing.T) {
		created := save(nil, "repeated", nil, []models.Properties{
			{Name: "stage", StringValue: new("dev"), IsCustomProperty: true},
			{Name: "stage", StringValue: new("prod"), IsCustomProperty: true},
		})
		assert.Equal(t, map[string]string{"stage": "prod"}, stringValues(created.GetCustomProperties()))
	})

	t.Run("a value can change type", func(t *testing.T) {
		created := save(nil, "type-change", nil, []models.Properties{{Name: "score", StringValue: new("high"), IsCustomProperty: true}})
		updated := save(created.GetID(), "type-change", nil, []models.Properties{{Name: "score", DoubleValue: new(0.9), IsCustomProperty: true}})

		require.Len(t, *updated.GetCustomProperties(), 1)
		score := (*updated.GetCustomProperties())[0]
		assert.Nil(t, score.StringValue)
		assert.Equal(t, 0.9, *score.DoubleValue)
	})
}
