package core

import (
	"errors"
	"fmt"

	"github.com/kubeflow/hub/internal/db/models"
	"github.com/kubeflow/hub/internal/mapper"
	"github.com/kubeflow/hub/pkg/api"
	"gorm.io/gorm"
)

// Compile-time assertion to ensure ModelRegistryService implements ModelRegistryApi
var _ api.ModelRegistryApi = (*ModelRegistryService)(nil)

type ModelRegistryService struct {
	artifactRepository           models.ArtifactRepository
	modelArtifactRepository      models.ModelArtifactRepository
	docArtifactRepository        models.DocArtifactRepository
	registeredModelRepository    models.RegisteredModelRepository
	modelVersionRepository       models.ModelVersionRepository
	servingEnvironmentRepository models.ServingEnvironmentRepository
	inferenceServiceRepository   models.InferenceServiceRepository
	serveModelRepository         models.ServeModelRepository
	experimentRepository         models.ExperimentRepository
	experimentRunRepository      models.ExperimentRunRepository
	dataSetRepository            models.DataSetRepository
	metricRepository             models.MetricRepository
	parameterRepository          models.ParameterRepository
	metricHistoryRepository      models.MetricHistoryRepository
	mapper                       mapper.EmbedMDMapper
	typesMap                     map[string]int32
}

func NewModelRegistryService(
	artifactRepository models.ArtifactRepository,
	modelArtifactRepository models.ModelArtifactRepository,
	docArtifactRepository models.DocArtifactRepository,
	registeredModelRepository models.RegisteredModelRepository,
	modelVersionRepository models.ModelVersionRepository,
	servingEnvironmentRepository models.ServingEnvironmentRepository,
	inferenceServiceRepository models.InferenceServiceRepository,
	serveModelRepository models.ServeModelRepository,
	experimentRepository models.ExperimentRepository,
	experimentRunRepository models.ExperimentRunRepository,
	dataSetRepository models.DataSetRepository,
	metricRepository models.MetricRepository,
	parameterRepository models.ParameterRepository,
	metricHistoryRepository models.MetricHistoryRepository,
	typesMap map[string]int32) *ModelRegistryService {
	return &ModelRegistryService{
		artifactRepository:           artifactRepository,
		modelArtifactRepository:      modelArtifactRepository,
		docArtifactRepository:        docArtifactRepository,
		registeredModelRepository:    registeredModelRepository,
		modelVersionRepository:       modelVersionRepository,
		servingEnvironmentRepository: servingEnvironmentRepository,
		inferenceServiceRepository:   inferenceServiceRepository,
		serveModelRepository:         serveModelRepository,
		experimentRepository:         experimentRepository,
		experimentRunRepository:      experimentRunRepository,
		dataSetRepository:            dataSetRepository,
		metricRepository:             metricRepository,
		parameterRepository:          parameterRepository,
		metricHistoryRepository:      metricHistoryRepository,
		mapper:                       *mapper.NewEmbedMDMapper(typesMap),
		typesMap:                     typesMap,
	}
}

// duplicateKeyError formats a conflict error without dereferencing optional nil name pointers.
func duplicateKeyError(entityType string, name, externalID *string) error {
	if name != nil {
		return fmt.Errorf("%s with name %s already exists: %w", entityType, *name, api.ErrConflict)
	}
	if externalID != nil {
		return fmt.Errorf("%s with externalId %s already exists: %w", entityType, *externalID, api.ErrConflict)
	}
	return fmt.Errorf("%s already exists: %w", entityType, api.ErrConflict)
}

// getByIDError maps the error of a repository GetByID to an API error. Only a missing row is
// a not found error. Any other failure, such as an unreachable database, is returned as it is,
// because clients take a not found answer as proof that the resource does not exist.
func getByIDError(entityType, id string, err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("no %s found for id %s: %w", entityType, id, api.ErrNotFound)
	}
	return err
}
