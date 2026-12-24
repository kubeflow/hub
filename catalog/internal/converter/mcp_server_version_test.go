package converter_test

import (
	"encoding/json"
	"testing"

	"github.com/kubeflow/hub/catalog/internal/catalog/mcpcatalog/models"
	"github.com/kubeflow/hub/catalog/internal/converter"
	dbmodels "github.com/kubeflow/hub/internal/platform/db/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A server stored without a version property must not gain one on the way out:
// the field is optional in the API model, and an empty string is a version a
// client has to special-case.
func TestConvertDbMCPServerToOpenapi_OmitsVersionWhenAbsent(t *testing.T) {
	baseName := "no-version-server"
	displayName := "No Version Server"
	server := &models.MCPServerImpl{
		Attributes: &models.MCPServerAttributes{
			Name: &baseName,
		},
		Properties: &[]dbmodels.Properties{
			{Name: "displayName", StringValue: &displayName},
		},
	}

	result := converter.ConvertDbMCPServerToOpenapi(server)
	require.NotNil(t, result)
	assert.Nil(t, result.Version)

	body, err := json.Marshal(result)
	require.NoError(t, err)
	assert.NotContains(t, string(body), `"version"`)
}

// The same conversion must keep a version the server does have.
func TestConvertDbMCPServerToOpenapi_KeepsVersionWhenPresent(t *testing.T) {
	baseName := "versioned-server"
	version := "1.0.0"
	server := &models.MCPServerImpl{
		Attributes: &models.MCPServerAttributes{
			Name: &baseName,
		},
		Properties: &[]dbmodels.Properties{
			{Name: "version", StringValue: &version},
		},
	}

	result := converter.ConvertDbMCPServerToOpenapi(server)
	require.NotNil(t, result)
	require.NotNil(t, result.Version)
	assert.Equal(t, version, *result.Version)
}
