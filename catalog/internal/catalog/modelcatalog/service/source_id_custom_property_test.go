package service

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/kubeflow/hub/catalog/internal/catalog/modelcatalog/models"
	"github.com/kubeflow/hub/internal/platform/db/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// newSourceGuardDB returns a gorm DB backed by sqlmock, so the source_id queries
// can be inspected without a database.
func newSourceGuardDB(t *testing.T, dryRun bool) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()

	mockDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = mockDB.Close() })

	db, err := gorm.Open(postgres.New(postgres.Config{Conn: mockDB}), &gorm.Config{
		Logger:                 logger.Default.LogMode(logger.Silent),
		DryRun:                 dryRun,
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
	})
	require.NoError(t, err)

	return db, mock
}

func TestCatalogModelSourceFilterIgnoresCustomSourceID(t *testing.T) {
	db, _ := newSourceGuardDB(t, true)

	listOptions := &models.CatalogModelListOptions{SourceIDs: &[]string{"vetted-source"}}
	query := applyCatalogModelListFilters(db.Model(&schema.Context{}), listOptions)

	stmt := query.Find(&[]schema.Context{}).Statement
	assert.Contains(t, stmt.SQL.String(), "cp.is_custom_property",
		"source filter must only match the defined source_id property")
	assert.Contains(t, stmt.Vars, false)
}

func TestCatalogModelDeleteBySourceIgnoresCustomSourceID(t *testing.T) {
	db, mock := newSourceGuardDB(t, false)
	repo := NewCatalogModelRepository(db, 1)

	mock.ExpectBegin()
	// Both statements must constrain the join to the defined source_id property,
	// otherwise a model whose customProperties carry a source_id naming another
	// source is deleted with that source.
	mock.ExpectExec(`"ContextProperty"\.is_custom_property`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`"ContextProperty"\.is_custom_property`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	require.NoError(t, repo.DeleteBySource("vetted-source"))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetSourceIDFromContextPropertiesIgnoresCustomProperty(t *testing.T) {
	custom := "spoofed-source"
	defined := "real-source"

	sourceID := getSourceIDFromContextProperties([]schema.ContextProperty{
		{Name: "source_id", IsCustomProperty: true, StringValue: &custom},
		{Name: "source_id", IsCustomProperty: false, StringValue: &defined},
	})

	assert.Equal(t, defined, sourceID)
}
