package service

import (
	"testing"

	"github.com/kubeflow/hub/internal/platform/db/schema"
	"github.com/stretchr/testify/assert"
)

func TestNamespaceArtifact(t *testing.T) {
	parentID := new(int32(12))

	tests := []struct {
		name     string
		value    *string
		parentID *int32
		stored   *string
	}{
		{name: "value", value: new("performance-1"), parentID: parentID, stored: new("12:performance-1")},
		{name: "value with a colon", value: new("hf:org/model"), parentID: parentID, stored: new("12:hf:org/model")},
		{name: "no value", value: nil, parentID: parentID, stored: nil},
		{name: "empty value", value: new(""), parentID: parentID, stored: new("")},
		{name: "no parent", value: new("performance-1"), parentID: nil, stored: new("performance-1")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			artifact := schema.Artifact{Name: tt.value, ExternalID: tt.value}
			NamespaceArtifact(&artifact, tt.parentID)

			assert.Equal(t, tt.stored, artifact.Name)
			assert.Equal(t, tt.stored, artifact.ExternalID)
			assert.Equal(t, tt.value, ArtifactDisplayValue(artifact.Name))
		})
	}

	// An artifact that was stored without its parent, before the upgrade.
	assert.Equal(t, new("hf:org/model"), ArtifactDisplayValue(new("hf:org/model")))
}
