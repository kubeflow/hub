package filter

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRelatedEntityQuery(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  string
	}{
		{name: "empty", query: " ", want: ""},
		{name: "no related condition", query: "provider = 'IBM'", want: ""},
		{
			name:  "related condition",
			query: "artifacts.use_case.string_value = 'chatbot'",
			want:  "use_case.string_value = 'chatbot'",
		},
		{
			name:  "own and related conditions",
			query: "provider = 'IBM' AND artifacts.ttft_p90 <= 100.5 AND license IN ('mit', 'apache-2.0') AND artifacts.hardware_type IN ('H100', 'A100')",
			want:  "ttft_p90 <= 100.5 AND hardware_type IN ('H100', 'A100')",
		},
		{
			name:  "related group",
			query: "(artifacts.a = 1 OR artifacts.b = true) AND provider = 'IBM'",
			want:  "(a = 1 OR b = true)",
		},
		{
			name:  "own condition in a group",
			query: "(provider = 'IBM' AND artifacts.a = 1) OR artifacts.b = 2",
			want:  "(a = 1) OR b = 2",
		},
		{
			name:  "own condition in an OR",
			query: "(provider = 'IBM' OR artifacts.a = 1) AND artifacts.b = 2",
			want:  "b = 2",
		},
		{
			name:  "prefix in a value",
			query: "name = 'artifacts.v1' AND artifacts.path = 'artifacts.v2'",
			want:  "path = 'artifacts.v2'",
		},
		{
			name:  "escaped property",
			query: "provider = 'IBM' AND `artifacts.my-property` = 'x'",
			want:  "`my-property` = 'x'",
		},
		{
			name:  "comment",
			query: "(artifacts.a = 1 -- first\n OR artifacts.b = '--' -- second\n)",
			want:  "(a = 1 OR b = '--')",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RelatedEntityQuery(tt.query, "artifacts.")
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)

			_, err = Parse(got)
			assert.NoError(t, err)
		})
	}

	_, err := RelatedEntityQuery("provider = ", "artifacts.")
	assert.Error(t, err)
}
