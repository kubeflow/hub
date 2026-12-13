package filter

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestArrayValuePropertyReference(t *testing.T) {
	for _, property := range []string{"architecture", "platform.architecture"} {
		t.Run(property, func(t *testing.T) {
			expr, err := Parse(property + ".array_value = 'ppc64le'")
			require.NoError(t, err)
			qb := &QueryBuilder{entityType: EntityTypeContext}
			ref := qb.BuildPropertyReference(expr)
			assert.Equal(t, property, ref.Name)
			assert.True(t, ref.IsCustom)
			assert.Equal(t, ArrayValueType, ref.ExplicitType)
			assert.Equal(t, ArrayValueType, ref.ValueType)
		})
	}
}

func TestArrayValueMembershipQuery(t *testing.T) {
	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN: "host=localhost user=test dbname=test sslmode=disable",
	}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	require.NoError(t, err)

	for _, query := range []string{
		"architecture.array_value = 'ppc64le'",
		"architecture.array_value = 'ppc64le' OR architecture.array_value = 'arm64'",
	} {
		t.Run(query, func(t *testing.T) {
			expr, err := Parse(query)
			require.NoError(t, err)
			qb := &QueryBuilder{entityType: EntityTypeContext, tablePrefix: "Context"}
			stmt := qb.BuildQuery(db.Table("Context"), expr).Find(&[]struct{ ID int32 }{}).Statement
			assert.Contains(t, stmt.SQL.String(), "IS JSON ARRAY")
			assert.Contains(t, stmt.SQL.String(), "::jsonb ?| array[")
			assert.Contains(t, stmt.Vars, "architecture")
			assert.NotContains(t, stmt.Vars, "architecture.array_value")
			assert.Contains(t, stmt.Vars, "ppc64le")
		})
	}
}

type arrayMappingStub struct{}

func (s *arrayMappingStub) GetMLMDEntityType(_ RestEntityType) EntityType {
	return EntityTypeContext
}

func (s *arrayMappingStub) GetPropertyDefinitionForRestEntity(_ RestEntityType, propertyName string) PropertyDefinition {
	if propertyName == "tasks" {
		return PropertyDefinition{
			Location:  PropertyTable,
			ValueType: ArrayValueType,
			Column:    "tasks",
		}
	}
	return PropertyDefinition{
		Location:  Custom,
		ValueType: StringValueType,
		Column:    propertyName,
	}
}

func (s *arrayMappingStub) IsChildEntity(_ RestEntityType) bool {
	return false
}

func TestArrayValueILIKEQuery(t *testing.T) {
	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN: "host=localhost user=test dbname=test sslmode=disable",
	}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	require.NoError(t, err)

	testCases := []struct {
		name         string
		query        string
		restEntity   RestEntityType
		mappingFuncs EntityMappingFunctions
		wantVar      string
		wantValue    string
	}{
		{
			name:      "explicit array_value custom property with ILIKE",
			query:     "architecture.array_value ILIKE '%arm%'",
			wantVar:   "architecture",
			wantValue: "%arm%",
		},
		{
			name:         "defined array property with ILIKE",
			query:        "tasks ILIKE '%text%'",
			restEntity:   "CatalogModel",
			mappingFuncs: &arrayMappingStub{},
			wantVar:      "tasks",
			wantValue:    "%text%",
		},
		{
			name:         "defined array property with ILIKE in OR",
			query:        "tasks ILIKE '%text%' OR tasks ILIKE '%code%'",
			restEntity:   "CatalogModel",
			mappingFuncs: &arrayMappingStub{},
			wantVar:      "tasks",
			wantValue:    "%text%",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			expr, err := Parse(tc.query)
			require.NoError(t, err)

			var qb *QueryBuilder
			if tc.mappingFuncs != nil {
				qb = NewQueryBuilderForRestEntity(tc.restEntity, tc.mappingFuncs)
			} else {
				qb = &QueryBuilder{entityType: EntityTypeContext, tablePrefix: "Context"}
			}

			stmt := qb.BuildQuery(db.Table("Context"), expr).Find(&[]struct{ ID int32 }{}).Statement
			sql := stmt.SQL.String()
			assert.NotContains(t, sql, ArrayValueType)
			assert.Contains(t, sql, StringValueType)
			assert.Contains(t, stmt.Vars, tc.wantVar)
			assert.Contains(t, stmt.Vars, tc.wantValue)
		})
	}
}

func TestNotEqualAngleBracketsOperator(t *testing.T) {
	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN: "host=localhost user=test dbname=test sslmode=disable",
	}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	require.NoError(t, err)

	t.Run("entity table column", func(t *testing.T) {
		expr, err := Parse("name <> 'test-model'")
		require.NoError(t, err)
		qb := &QueryBuilder{entityType: EntityTypeContext, tablePrefix: "Context"}
		stmt := qb.BuildQuery(db.Table("Context"), expr).Find(&[]struct{ ID int32 }{}).Statement
		assert.Contains(t, stmt.SQL.String(), `"Context".name != $1`)
		assert.NotContains(t, stmt.SQL.String(), `"Context".name = $1`)
		assert.Equal(t, []any{"test-model"}, stmt.Vars)
	})

	t.Run("custom property", func(t *testing.T) {
		expr, err := Parse("framework <> 'pytorch'")
		require.NoError(t, err)
		qb := &QueryBuilder{entityType: EntityTypeContext, tablePrefix: "Context"}
		stmt := qb.BuildQuery(db.Table("Context"), expr).Find(&[]struct{ ID int32 }{}).Statement
		assert.Contains(t, stmt.SQL.String(), "string_value != $2")
		assert.NotContains(t, stmt.SQL.String(), "string_value = $2")
		assert.Equal(t, []any{"framework", "pytorch"}, stmt.Vars)
	})

	t.Run("array_value json property", func(t *testing.T) {
		expr, err := Parse("architecture.array_value <> 'ppc64le'")
		require.NoError(t, err)
		qb := &QueryBuilder{entityType: EntityTypeContext, tablePrefix: "Context"}
		stmt := qb.BuildQuery(db.Table("Context"), expr).Find(&[]struct{ ID int32 }{}).Statement
		assert.Contains(t, stmt.SQL.String(), "IS NOT JSON ARRAY OR NOT")
		assert.Contains(t, stmt.SQL.String(), "::jsonb ?| array[")
		assert.Contains(t, stmt.Vars, "architecture")
		assert.Contains(t, stmt.Vars, "ppc64le")
	})
}

func TestInOperatorTypeInference(t *testing.T) {
	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN: "host=localhost user=test dbname=test sslmode=disable",
	}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	require.NoError(t, err)

	tests := []struct {
		name               string
		query              string
		expectedSQLSubstrs []string
		excludedSQLSubstr  string
	}{
		{
			name:               "integer list infers int_value and double_value",
			query:              "priority IN (1, 2)",
			expectedSQLSubstrs: []string{"int_value IN ($2,$3)", "double_value IN ($4,$5)"},
			excludedSQLSubstr:  "string_value",
		},
		{
			name:               "float list infers double_value",
			query:              "score IN (1.5, 2.5)",
			expectedSQLSubstrs: []string{"double_value IN ($2,$3)"},
			excludedSQLSubstr:  "string_value",
		},
		{
			name:               "boolean list infers bool_value",
			query:              "enabled IN (true, false)",
			expectedSQLSubstrs: []string{"bool_value IN ($2,$3)"},
			excludedSQLSubstr:  "string_value",
		},
		{
			name:               "string list infers string_value",
			query:              "framework IN ('pytorch', 'tensorflow')",
			expectedSQLSubstrs: []string{"string_value IN ($2,$3)"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expr, err := Parse(tt.query)
			require.NoError(t, err)
			qb := &QueryBuilder{entityType: EntityTypeContext, tablePrefix: "Context"}
			stmt := qb.BuildQuery(db.Table("Context"), expr).Find(&[]struct{ ID int32 }{}).Statement
			sql := stmt.SQL.String()
			for _, substr := range tt.expectedSQLSubstrs {
				assert.Contains(t, sql, substr)
			}
			if tt.excludedSQLSubstr != "" {
				assert.NotContains(t, sql, tt.excludedSQLSubstr)
			}
		})
	}

	t.Run("inferValueTypeFromInterface handles empty and nil-leading slices", func(t *testing.T) {
		qb := &QueryBuilder{entityType: EntityTypeContext}
		assert.Equal(t, StringValueType, qb.inferValueTypeFromInterface([]any{}))
		assert.Equal(t, IntValueType, qb.inferValueTypeFromInterface([]any{nil, int64(42)}))
	})
}
