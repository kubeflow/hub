package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseReadOnlyMode(t *testing.T) {
	testCases := []struct {
		name     string
		raw      string
		expected bool
	}{
		{name: "unset", raw: "", expected: false},
		{name: "false", raw: "false", expected: false},
		{name: "false uppercase", raw: "FALSE", expected: false},
		{name: "zero", raw: "0", expected: false},
		{name: "true", raw: "true", expected: true},
		{name: "TRUE", raw: "TRUE", expected: true},
		{name: "True", raw: "True", expected: true},
		{name: "t", raw: "t", expected: true},
		{name: "T", raw: "T", expected: true},
		{name: "one", raw: "1", expected: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			readOnly, err := parseReadOnlyMode(tc.raw)

			require.NoError(t, err)
			assert.Equal(t, tc.expected, readOnly)
		})
	}
}

func TestParseReadOnlyMode_InvalidValues(t *testing.T) {
	for _, raw := range []string{"yes", "no", "on", "off", "enable", "2", " true "} {
		t.Run(raw, func(t *testing.T) {
			readOnly, err := parseReadOnlyMode(raw)

			assert.Error(t, err)
			assert.False(t, readOnly)
			assert.Contains(t, err.Error(), "MR_READ_ONLY")
			assert.Contains(t, err.Error(), raw)
		})
	}
}
