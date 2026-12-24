package core_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/kubeflow/hub/pkg/api"
	"github.com/kubeflow/hub/pkg/openapi"
	"github.com/stretchr/testify/assert"
)

func TestLookupByIdErrors(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	lookups := func(service api.ModelRegistryApi) map[string]func(id string) error {
		return map[string]func(id string) error{
			"registered model":    func(id string) error { _, err := service.GetRegisteredModelById(id); return err },
			"model version":       func(id string) error { _, err := service.GetModelVersionById(id); return err },
			"artifact":            func(id string) error { _, err := service.GetArtifactById(id); return err },
			"model artifact":      func(id string) error { _, err := service.GetModelArtifactById(id); return err },
			"serving environment": func(id string) error { _, err := service.GetServingEnvironmentById(id); return err },
			"inference service":   func(id string) error { _, err := service.GetInferenceServiceById(id); return err },
			"serve model":         func(id string) error { _, err := service.GetServeModelById(id); return err },
			"experiment":          func(id string) error { _, err := service.GetExperimentById(id); return err },
			"experiment run":      func(id string) error { _, err := service.GetExperimentRunById(id); return err },
			"registered model of an inference service": func(id string) error {
				_, err := service.GetRegisteredModelByInferenceService(id)
				return err
			},
			"model version of an inference service": func(id string) error {
				_, err := service.GetModelVersionByInferenceService(id)
				return err
			},
			"serving environment of a new inference service": func(id string) error {
				_, err := service.UpsertInferenceService(&openapi.InferenceService{ServingEnvironmentId: id, RegisteredModelId: "1"})
				return err
			},
		}
	}

	t.Run("a missing row is not found", func(t *testing.T) {
		for name, lookup := range lookups(createModelRegistryService(t, db)) {
			t.Run(name, func(t *testing.T) {
				err := lookup("999999")
				assert.ErrorIs(t, err, api.ErrNotFound)
				assert.ErrorContains(t, err, "found for id 999999")
			})
		}
	})

	t.Run("a database failure is an internal error", func(t *testing.T) {
		// Queries fail once the context is canceled, as they do when the database is unreachable.
		ctx, cancel := context.WithCancel(context.Background())
		service := createModelRegistryService(t, db.WithContext(ctx))
		cancel()

		for name, lookup := range lookups(service) {
			t.Run(name, func(t *testing.T) {
				err := lookup("1")
				assert.ErrorIs(t, err, context.Canceled)
				assert.Equal(t, http.StatusInternalServerError, api.ErrToStatus(err))
			})
		}
	})
}
