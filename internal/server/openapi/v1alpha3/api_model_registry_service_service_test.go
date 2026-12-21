package v1alpha3

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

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
			expected:    "name = 'my-artifact''s-name'",
		},
		{
			name:        "single quotes escaped in externalID",
			filterQuery: "",
			nameParam:   "",
			externalID:  "ext-'123'",
			expected:    "externalId = 'ext-''123'''",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := buildCombinedFilterQuery(tc.filterQuery, tc.nameParam, tc.externalID)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestBuildListOptionParameters(t *testing.T) {
	s := &ModelRegistryServiceAPIService{}

	opts, err := s.buildListOption("", "", "", "", "")
	assert.NoError(t, err)
	assert.Nil(t, opts.PageSize)
	assert.Nil(t, opts.OrderBy)
	assert.Nil(t, opts.SortOrder)

	opts, err = s.buildListOption("", "100", model.ORDERBYFIELD_ID, model.SORTORDER_DESC, "")
	assert.NoError(t, err)
	if assert.NotNil(t, opts.PageSize) {
		assert.Equal(t, int32(100), *opts.PageSize)
	}
	if assert.NotNil(t, opts.SortOrder) {
		assert.Equal(t, string(model.SORTORDER_DESC), *opts.SortOrder)
	}

	for _, bad := range []string{"0", "-1", "abc", "1000000000"} {
		_, err := s.buildListOption("", bad, "", "", "")
		assert.True(t, errors.Is(err, api.ErrBadRequest), "pageSize %q should be rejected with ErrBadRequest, got %v", bad, err)
	}

	for _, bad := range []model.SortOrder{"desc", "BOGUS"} {
		_, err := s.buildListOption("", "", "", bad, "")
		assert.True(t, errors.Is(err, api.ErrBadRequest), "sortOrder %q should be rejected with ErrBadRequest, got %v", bad, err)
	}

	for _, bad := range []model.OrderByField{"BOGUS", "id; DROP TABLE x"} {
		_, err := s.buildListOption("", "", bad, "", "")
		assert.True(t, errors.Is(err, api.ErrBadRequest), "orderBy %q should be rejected with ErrBadRequest, got %v", bad, err)
	}
}
