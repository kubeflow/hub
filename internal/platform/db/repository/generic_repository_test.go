package repository

import (
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/kubeflow/hub/internal/platform/db/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()

	mockDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = mockDB.Close() })

	db, err := gorm.Open(postgres.New(postgres.Config{Conn: mockDB}), &gorm.Config{
		Logger:               logger.Default.LogMode(logger.Silent),
		DisableAutomaticPing: true,
	})
	require.NoError(t, err)

	return db, mock
}

func TestFindPropertiesByEntityIDs(t *testing.T) {
	const query = `SELECT \* FROM "ContextProperty" WHERE context_id IN`

	t.Run("groups properties by entity across batches", func(t *testing.T) {
		db, mock := newMockDB(t)

		entityIDs := make([]int32, propertyBatchSize+1)
		firstBatch := make([]driver.Value, propertyBatchSize)
		for i := range entityIDs {
			entityIDs[i] = int32(i + 1)
			if i < propertyBatchSize {
				firstBatch[i] = entityIDs[i]
			}
		}
		lastID := entityIDs[propertyBatchSize]

		columns := []string{"context_id", "name"}
		mock.ExpectQuery(query).WithArgs(firstBatch...).WillReturnRows(sqlmock.NewRows(columns).
			AddRow(1, "owner").
			AddRow(2, "owner").
			AddRow(1, "team"))
		mock.ExpectQuery(query).WithArgs(lastID).WillReturnRows(sqlmock.NewRows(columns).
			AddRow(lastID, "owner"))

		properties, err := FindPropertiesByEntityIDs[schema.ContextProperty](db, "context_id", entityIDs)
		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())

		assert.Equal(t, map[int32][]schema.ContextProperty{
			1:      {{ContextID: 1, Name: "owner"}, {ContextID: 1, Name: "team"}},
			2:      {{ContextID: 2, Name: "owner"}},
			lastID: {{ContextID: lastID, Name: "owner"}},
		}, properties)
	})

	t.Run("runs no query without entities", func(t *testing.T) {
		db, _ := newMockDB(t)

		properties, err := FindPropertiesByEntityIDs[schema.ContextProperty](db, "context_id", nil)
		require.NoError(t, err)
		assert.Empty(t, properties)
	})

	t.Run("returns query errors", func(t *testing.T) {
		db, mock := newMockDB(t)
		queryErr := errors.New("connection lost")
		mock.ExpectQuery(query).WillReturnError(queryErr)

		_, err := FindPropertiesByEntityIDs[schema.ContextProperty](db, "context_id", []int32{1})
		require.ErrorIs(t, err, queryErr)
	})
}
