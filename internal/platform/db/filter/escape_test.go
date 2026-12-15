package filter

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// EscapeStringLiteral must produce a literal the lexer accepts and that parses
// back to the original value, for quotes, backslashes and the two together.
func TestEscapeStringLiteralRoundTrip(t *testing.T) {
	values := []string{
		"v1",
		"it's",
		`back\`,
		`a\\b`,
		`'`,
		`\`,
		`a\'b`,
		`quote'and\backslash`,
	}

	for _, value := range values {
		t.Run(value, func(t *testing.T) {
			query := "name = '" + EscapeStringLiteral(value) + "'"

			expr, err := Parse(query)
			require.NoError(t, err, "escaped query must parse: %s", query)
			require.NotNil(t, expr)
			require.True(t, expr.IsLeaf)
			assert.Equal(t, "name", expr.Property)
			assert.Equal(t, "=", expr.Operator)
			assert.Equal(t, value, expr.Value)
		})
	}
}
