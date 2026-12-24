package service

import (
	"strconv"
	"strings"

	"github.com/kubeflow/hub/internal/platform/db/schema"
)

// NamespaceArtifact puts the ID of its parent in front of the name and the external ID of an
// artifact that is about to be stored. Both are unique in the database, and the same model can
// be in several sources, with the same artifacts.
func NamespaceArtifact(artifact *schema.Artifact, parentID *int32) {
	artifact.Name = StoredArtifactValue(artifact.Name, parentID)
	artifact.ExternalID = StoredArtifactValue(artifact.ExternalID, parentID)
}

// StoredArtifactValue returns what is stored for the name or the external ID of an artifact
// that belongs to parentID, "<parent ID>:<value>".
func StoredArtifactValue(value *string, parentID *int32) *string {
	if parentID == nil || value == nil || *value == "" {
		return value
	}
	return new(strconv.FormatInt(int64(*parentID), 10) + ":" + *value)
}

// ArtifactDisplayValue returns the name or the external ID of an artifact without the ID of
// its parent.
func ArtifactDisplayValue(stored *string) *string {
	if stored == nil {
		return nil
	}
	parentID, value, found := strings.Cut(*stored, ":")
	if !found {
		return stored
	}
	if _, err := strconv.ParseInt(parentID, 10, 32); err != nil {
		return stored
	}
	return &value
}
