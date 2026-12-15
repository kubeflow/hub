package core_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/kubeflow/hub/internal/core"
	"github.com/kubeflow/hub/internal/db/models"
	platformerrors "github.com/kubeflow/hub/internal/platform/errors"
	"github.com/kubeflow/hub/pkg/api"
	"github.com/kubeflow/hub/pkg/openapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// erroringRegisteredModelRepository returns a fixed error from every method, so
// a test can stand in for a repository whose backend is unavailable.
type erroringRegisteredModelRepository struct{ err error }

func (f erroringRegisteredModelRepository) GetByID(int32) (models.RegisteredModel, error) {
	return nil, f.err
}

func (f erroringRegisteredModelRepository) List(models.RegisteredModelListOptions) (*models.ListWrapper[models.RegisteredModel], error) {
	return nil, f.err
}

func (f erroringRegisteredModelRepository) Save(models.RegisteredModel) (models.RegisteredModel, error) {
	return nil, f.err
}

func serviceWithRegisteredModelRepository(err error) *core.ModelRegistryService {
	return core.NewModelRegistryService(
		nil, nil, nil,
		erroringRegisteredModelRepository{err: err},
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
}

// A repository failure while looking up the parent must surface as a backend
// error, not as a 404 for a registered model that may well exist.
func TestParentLookupRepositoryFailureIsNotNotFound(t *testing.T) {
	backendErr := errors.New("dial tcp 127.0.0.1:3306: connect: connection refused")
	service := serviceWithRegisteredModelRepository(backendErr)

	t.Run("registered model getter returns the backend failure", func(t *testing.T) {
		model, err := service.GetRegisteredModelById("1")
		require.Error(t, err)
		assert.Nil(t, model)
		assert.False(t, errors.Is(err, api.ErrNotFound), "a backend failure must not be reported as not found")
		assert.ErrorIs(t, err, backendErr)
	})

	t.Run("model version create returns the backend failure", func(t *testing.T) {
		parentID := "1"
		version, err := service.UpsertModelVersion(&openapi.ModelVersion{Name: "orphan"}, &parentID)
		require.Error(t, err)
		assert.Nil(t, version)
		assert.False(t, errors.Is(err, api.ErrNotFound), "a backend failure must not be reported as 404")
		assert.ErrorIs(t, err, backendErr)
	})
}

// A genuine miss is still reported as not found, so the create routes keep
// returning 404.
func TestParentLookupGenuineMissStaysNotFound(t *testing.T) {
	miss := fmt.Errorf("%w: %w: %v", platformerrors.ErrNotFound, errors.New("registered model by id not found"), "record not found")
	service := serviceWithRegisteredModelRepository(miss)

	parentID := "1"
	version, err := service.UpsertModelVersion(&openapi.ModelVersion{Name: "orphan"}, &parentID)
	require.Error(t, err)
	assert.Nil(t, version)
	assert.ErrorIs(t, err, api.ErrNotFound)
}
