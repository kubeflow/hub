package testutils

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// CountQueries returns a counter that grows each time db reads from the given table.
func CountQueries(t *testing.T, db *gorm.DB, table string) *int {
	t.Helper()

	count := new(int)
	err := db.Callback().Query().After("gorm:query").Register("testutils:count_queries_"+table, func(tx *gorm.DB) {
		if tx.Statement.Table == table {
			*count++
		}
	})
	require.NoError(t, err)

	return count
}
