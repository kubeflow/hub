package core

import (
	"testing"

	"github.com/kubeflow/hub/internal/db/models"
	"github.com/kubeflow/hub/internal/defaults"
	"github.com/kubeflow/hub/pkg/api"
	"github.com/kubeflow/hub/pkg/openapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type stubArtifactRepository struct {
	artifact models.Artifact
}

func (s *stubArtifactRepository) GetByID(_ int32) (models.Artifact, error) {
	return s.artifact, nil
}

func (s *stubArtifactRepository) List(_ models.ArtifactListOptions) (*models.ListWrapper[models.Artifact], error) {
	return &models.ListWrapper[models.Artifact]{}, nil
}

type stubModelArtifactRepository struct {
	models.ModelArtifactRepository
	saveErr error
}

func (s *stubModelArtifactRepository) Save(_ models.ModelArtifact, _ *int32) (models.ModelArtifact, error) {
	return nil, s.saveErr
}

type stubDocArtifactRepository struct {
	models.DocArtifactRepository
	saveErr error
}

func (s *stubDocArtifactRepository) Save(_ models.DocArtifact, _ *int32) (models.DocArtifact, error) {
	return nil, s.saveErr
}

type stubDataSetRepository struct {
	models.DataSetRepository
	saveErr error
}

func (s *stubDataSetRepository) Save(_ models.DataSet, _ *int32) (models.DataSet, error) {
	return nil, s.saveErr
}

type stubMetricRepository struct {
	models.MetricRepository
	saveErr error
}

func (s *stubMetricRepository) Save(_ models.Metric, _ *int32) (models.Metric, error) {
	return nil, s.saveErr
}

type stubParameterRepository struct {
	models.ParameterRepository
	saveErr error
}

func (s *stubParameterRepository) Save(_ models.Parameter, _ *int32) (models.Parameter, error) {
	return nil, s.saveErr
}

func ptrOf[T any](v T) *T {
	return &v
}

func newArtifactTestTypesMap() map[string]int32 {
	return map[string]int32{
		defaults.RegisteredModelTypeName:    1,
		defaults.ModelVersionTypeName:       2,
		defaults.ModelArtifactTypeName:      3,
		defaults.DocArtifactTypeName:        4,
		defaults.ServingEnvironmentTypeName: 5,
		defaults.InferenceServiceTypeName:   6,
		defaults.ServeModelTypeName:         7,
		defaults.ExperimentTypeName:         8,
		defaults.ExperimentRunTypeName:      9,
		defaults.DataSetTypeName:            10,
		defaults.MetricTypeName:             11,
		defaults.MetricHistoryTypeName:      12,
		defaults.ParameterTypeName:          13,
	}
}

func TestUpsertArtifactDuplicateKeyNilName(t *testing.T) {
	id32 := int32(1)
	idStr := "1"
	typesMap := newArtifactTestTypesMap()

	var nilNameModel models.ModelArtifact = &models.ModelArtifactImpl{
		ID:               &id32,
		TypeID:           ptrOf(typesMap[defaults.ModelArtifactTypeName]),
		Attributes:       &models.ModelArtifactAttributes{},
		Properties:       &[]models.Properties{},
		CustomProperties: &[]models.Properties{},
	}
	var nilNameDoc models.DocArtifact = &models.BaseEntity[models.DocArtifactAttributes]{
		ID:               &id32,
		TypeID:           ptrOf(typesMap[defaults.DocArtifactTypeName]),
		Attributes:       &models.DocArtifactAttributes{},
		Properties:       &[]models.Properties{},
		CustomProperties: &[]models.Properties{},
	}
	var nilNameDataSet models.DataSet = &models.DataSetImpl{
		ID:               &id32,
		TypeID:           ptrOf(typesMap[defaults.DataSetTypeName]),
		Attributes:       &models.DataSetAttributes{},
		Properties:       &[]models.Properties{},
		CustomProperties: &[]models.Properties{},
	}
	var nilNameMetric models.Metric = &models.MetricImpl{
		ID:               &id32,
		TypeID:           ptrOf(typesMap[defaults.MetricTypeName]),
		Attributes:       &models.MetricAttributes{},
		Properties:       &[]models.Properties{},
		CustomProperties: &[]models.Properties{},
	}
	var nilNameParam models.Parameter = &models.ParameterImpl{
		ID:               &id32,
		TypeID:           ptrOf(typesMap[defaults.ParameterTypeName]),
		Attributes:       &models.ParameterAttributes{},
		Properties:       &[]models.Properties{},
		CustomProperties: &[]models.Properties{},
	}
	var namedModel models.ModelArtifact = &models.ModelArtifactImpl{
		ID:     &id32,
		TypeID: ptrOf(typesMap[defaults.ModelArtifactTypeName]),
		Attributes: &models.ModelArtifactAttributes{
			Name: ptrOf("named-model-artifact"),
		},
		Properties:       &[]models.Properties{},
		CustomProperties: &[]models.Properties{},
	}

	testCases := []struct {
		name           string
		existing       models.Artifact
		input          *openapi.Artifact
		expectedSubstr string
	}{
		{
			name:     "model artifact with nil name and duplicate externalId",
			existing: models.Artifact{ModelArtifact: &nilNameModel},
			input: &openapi.Artifact{
				ModelArtifact: &openapi.ModelArtifact{
					Id:         &idStr,
					ExternalId: ptrOf("dup-model-ext-id"),
				},
			},
			expectedSubstr: "dup-model-ext-id",
		},
		{
			name:     "doc artifact with nil name and duplicate externalId",
			existing: models.Artifact{DocArtifact: &nilNameDoc},
			input: &openapi.Artifact{
				DocArtifact: &openapi.DocArtifact{
					Id:         &idStr,
					ExternalId: ptrOf("dup-doc-ext-id"),
				},
			},
			expectedSubstr: "dup-doc-ext-id",
		},
		{
			name:     "dataset artifact with nil name and duplicate externalId",
			existing: models.Artifact{DataSet: &nilNameDataSet},
			input: &openapi.Artifact{
				DataSet: &openapi.DataSet{
					Id:         &idStr,
					ExternalId: ptrOf("dup-dataset-ext-id"),
				},
			},
			expectedSubstr: "dup-dataset-ext-id",
		},
		{
			name:     "metric artifact with nil name and duplicate externalId",
			existing: models.Artifact{Metric: &nilNameMetric},
			input: &openapi.Artifact{
				Metric: &openapi.Metric{
					Id:         &idStr,
					Value:      ptrOf(0.95),
					ExternalId: ptrOf("dup-metric-ext-id"),
				},
			},
			expectedSubstr: "dup-metric-ext-id",
		},
		{
			name:     "parameter artifact with nil name and duplicate externalId",
			existing: models.Artifact{Parameter: &nilNameParam},
			input: &openapi.Artifact{
				Parameter: &openapi.Parameter{
					Id:         &idStr,
					ExternalId: ptrOf("dup-param-ext-id"),
				},
			},
			expectedSubstr: "dup-param-ext-id",
		},
		{
			name:     "model artifact with nil name and nil externalId",
			existing: models.Artifact{ModelArtifact: &nilNameModel},
			input: &openapi.Artifact{
				ModelArtifact: &openapi.ModelArtifact{
					Id: &idStr,
				},
			},
			expectedSubstr: "model artifact already exists",
		},
		{
			name:     "model artifact with non-nil name still reports name",
			existing: models.Artifact{ModelArtifact: &namedModel},
			input: &openapi.Artifact{
				ModelArtifact: &openapi.ModelArtifact{
					Id:         &idStr,
					ExternalId: ptrOf("dup-named-ext-id"),
				},
			},
			expectedSubstr: "named-model-artifact",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewModelRegistryService(
				&stubArtifactRepository{artifact: tc.existing},
				&stubModelArtifactRepository{saveErr: gorm.ErrDuplicatedKey},
				&stubDocArtifactRepository{saveErr: gorm.ErrDuplicatedKey},
				nil,
				nil,
				nil,
				nil,
				nil,
				nil,
				nil,
				&stubDataSetRepository{saveErr: gorm.ErrDuplicatedKey},
				&stubMetricRepository{saveErr: gorm.ErrDuplicatedKey},
				&stubParameterRepository{saveErr: gorm.ErrDuplicatedKey},
				nil,
				typesMap,
			)

			result, err := svc.UpsertArtifact(tc.input)
			require.Error(t, err)
			assert.Nil(t, result)
			assert.ErrorIs(t, err, api.ErrConflict)
			assert.Contains(t, err.Error(), tc.expectedSubstr)
		})
	}
}
