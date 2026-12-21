package dbutil

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	platformerrors "github.com/kubeflow/hub/internal/platform/errors"
)

func duplicateKeyWithConstraint(constraint string) error {
	return &pgconn.PgError{Code: "23505", ConstraintName: constraint}
}

func TestConflictErrorNamesTheColumnThatCollided(t *testing.T) {
	artifactName := "artifact-a"
	externalID := "ext-a"

	tests := []struct {
		nameField  *string
		externalID *string
		err        error
		want       string
	}{
		{
			err:        duplicateKeyWithConstraint("idx_artifact_external_id"),
			nameField:  &artifactName,
			externalID: &externalID,
			want:       "model artifact with externalId ext-a already exists",
		},
		{
			err:        duplicateKeyWithConstraint("idx_artifact_name"),
			nameField:  &artifactName,
			externalID: &externalID,
			want:       "model artifact with name artifact-a already exists",
		},
		{
			// A payload that carries only an external id used to panic on the name dereference.
			err:        duplicateKeyWithConstraint("idx_artifact_external_id"),
			nameField:  nil,
			externalID: &externalID,
			want:       "model artifact with externalId ext-a already exists",
		},
		{
			err:        duplicateKeyWithConstraint("idx_artifact_uri"),
			nameField:  nil,
			externalID: nil,
			want:       "model artifact already exists",
		},
		{
			// The database did not say which column collided: keep naming a field when there is one.
			err:        errors.New("duplicate key value violates unique constraint"),
			nameField:  &artifactName,
			externalID: nil,
			want:       "model artifact with name artifact-a already exists",
		},
	}

	for _, tt := range tests {
		got := ConflictError("model artifact", tt.err, tt.nameField, tt.externalID)
		if !strings.Contains(got.Error(), tt.want) {
			t.Fatalf("ConflictError() = %q, want it to contain %q", got.Error(), tt.want)
		}
		if !errors.Is(got, platformerrors.ErrConflict) {
			t.Fatalf("ConflictError() = %v, want it to wrap ErrConflict", got)
		}
	}
}

func TestConflictErrorReadsCorrectlyForAnEmptyValue(t *testing.T) {
	empty := ""
	name := "artifact-a"

	got := ConflictError("model artifact", duplicateKeyWithConstraint("idx_artifact_external_id"), &name, &empty)
	if !strings.Contains(got.Error(), "model artifact with an empty externalId already exists") {
		t.Fatalf("ConflictError() = %q, want it to describe an empty external id", got.Error())
	}

	got = ConflictError("model artifact", duplicateKeyWithConstraint("idx_artifact_name"), &empty, nil)
	if !strings.Contains(got.Error(), "model artifact with an empty name already exists") {
		t.Fatalf("ConflictError() = %q, want it to describe an empty name", got.Error())
	}
}

func TestConflictErrorOnASharedExternalIdConstraint(t *testing.T) {
	// Registered models and model versions share one MLMD context table, so one constraint covers both.
	externalID := "ext-a"
	got := ConflictError("model version", duplicateKeyWithConstraint("Context_external_id_key"), nil, &externalID)
	if !strings.Contains(got.Error(), "model version with externalId ext-a already exists") {
		t.Fatalf("ConflictError() = %q, want the externalId message", got.Error())
	}
}
