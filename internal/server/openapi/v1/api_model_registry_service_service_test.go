package v1

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kubeflow/hub/internal/platform/db/filter"
	"github.com/kubeflow/hub/pkg/api"
	model "github.com/kubeflow/hub/pkg/openapi"
)

func TestBuildCombinedFilterQuery(t *testing.T) {
	testCases := []struct {
		name        string
		filterQuery string
		nameParam   string
		externalID  string
		expected    string
	}{
		{
			name:        "empty parameters",
			filterQuery: "",
			nameParam:   "",
			externalID:  "",
			expected:    "",
		},
		{
			name:        "only filter query",
			filterQuery: "state = 'LIVE'",
			nameParam:   "",
			externalID:  "",
			expected:    "(state = 'LIVE')",
		},
		{
			name:        "only name parameter",
			filterQuery: "",
			nameParam:   "my-artifact",
			externalID:  "",
			expected:    "name = 'my-artifact'",
		},
		{
			name:        "only externalID parameter",
			filterQuery: "",
			nameParam:   "",
			externalID:  "ext-123",
			expected:    "externalId = 'ext-123'",
		},
		{
			name:        "name takes precedence over externalID",
			filterQuery: "",
			nameParam:   "my-artifact",
			externalID:  "ext-123",
			expected:    "name = 'my-artifact'",
		},
		{
			name:        "filter query with name",
			filterQuery: "state = 'LIVE'",
			nameParam:   "my-artifact",
			externalID:  "",
			expected:    "(state = 'LIVE') AND name = 'my-artifact'",
		},
		{
			name:        "filter query with externalID",
			filterQuery: "state = 'LIVE'",
			nameParam:   "",
			externalID:  "ext-123",
			expected:    "(state = 'LIVE') AND externalId = 'ext-123'",
		},
		{
			name:        "single quotes escaped in name",
			filterQuery: "",
			nameParam:   "my-artifact's-name",
			externalID:  "",
			expected:    `name = 'my-artifact\'s-name'`,
		},
		{
			name:        "single quotes escaped in externalID",
			filterQuery: "",
			nameParam:   "",
			externalID:  "ext-'123'",
			expected:    `externalId = 'ext-\'123\''`,
		},
		{
			name:        "backslash escaped in name",
			filterQuery: "",
			nameParam:   `back\`,
			externalID:  "",
			expected:    `name = 'back\\'`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := buildCombinedFilterQuery(tc.filterQuery, tc.nameParam, tc.externalID)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestBuildListOptionOrderBy(t *testing.T) {
	s := &ModelRegistryServiceAPIService{}

	for _, field := range model.AllowedOrderByFieldEnumValues {
		opts, err := s.buildListOption("", "", field, "", "")
		assert.NoError(t, err, "orderBy %q should be accepted", field)
		if assert.NotNil(t, opts.OrderBy) {
			assert.Equal(t, string(field), *opts.OrderBy)
		}
	}

	opts, err := s.buildListOption("", "", "", "", "")
	assert.NoError(t, err)
	assert.Nil(t, opts.OrderBy)

	for _, bad := range []model.OrderByField{"BOGUS", "name", "id", "id; DROP TABLE x"} {
		_, err := s.buildListOption("", "", bad, "", "")
		assert.True(t, errors.Is(err, api.ErrBadRequest), "orderBy %q should be rejected with ErrBadRequest, got %v", bad, err)
	}
}

// A name that reaches the list handlers through ?name= must survive the trip
// into a filter query and back out of the parser unchanged, otherwise the
// request fails with a syntax error or silently matches nothing.
func TestBuildCombinedFilterQueryRoundTrip(t *testing.T) {
	values := []string{"v1", "it's", `back\`, `a\\b`, `quote'and\backslash`}

	for _, value := range values {
		t.Run(value, func(t *testing.T) {
			query := buildCombinedFilterQuery("", value, "")
			expr, err := filter.Parse(query)
			assert.NoError(t, err, "query must parse: %s", query)
			if assert.NotNil(t, expr) {
				assert.Equal(t, "name", expr.Property)
				assert.Equal(t, "=", expr.Operator)
				assert.Equal(t, value, expr.Value)
			}
		})
	}
}
