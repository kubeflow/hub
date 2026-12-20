package core

import (
	"fmt"
	"strings"

	"github.com/kubeflow/hub/internal/db/models"
	"github.com/kubeflow/hub/internal/mapper"
	"github.com/kubeflow/hub/internal/platform/db/dbutil"
	"github.com/kubeflow/hub/pkg/api"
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

// duplicateKeyError reports a conflict that names the field which actually collided. The message
// logic lives in dbutil so it can be tested without a database.
func duplicateKeyError(entityType string, err error, name, externalID *string) error {
	return dbutil.ConflictError(entityType, err, name, externalID)
}
