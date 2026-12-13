package converter

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/golang/glog"
	"github.com/kubeflow/hub/internal/db/models"
	"github.com/kubeflow/hub/pkg/api"
	"github.com/kubeflow/hub/pkg/openapi"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

const mlmdStructPrefix = "mlmd-struct::"

// MapEmbedMDCustomProperties maps EmbedMD custom properties model to OpenAPI one
func MapEmbedMDCustomProperties(source []models.Properties) (map[string]openapi.MetadataValue, error) {
	data := make(map[string]openapi.MetadataValue)

	for _, v := range source {
		// Skip experiment properties as they are now available as top-level fields
		if v.Name == "experiment_id" || v.Name == "experiment_run_id" {
			continue
		}

		customValue := openapi.MetadataValue{}

		if v.IntValue != nil {
			customValue.MetadataIntValue = NewMetadataIntValue(strconv.FormatInt(int64(*v.IntValue), 10))
		} else if v.StringValue != nil {
			if strings.HasPrefix(*v.StringValue, mlmdStructPrefix) {
				decodedStruct, err := decodeStruct(*v.StringValue)
				if err != nil {
					return nil, err
				}

				asJSON, err := json.Marshal(decodedStruct.AsMap())
				if err != nil {
					return nil, err
				}

				// struct_value is base64-encoded JSON, the same format the write path decodes.
				customValue.MetadataStructValue = NewMetadataStructValue(base64.StdEncoding.EncodeToString(asJSON))
			} else {
				customValue.MetadataStringValue = NewMetadataStringValue(*v.StringValue)
			}
		} else if v.BoolValue != nil {
			customValue.MetadataBoolValue = NewMetadataBoolValue(*v.BoolValue)
		} else if v.DoubleValue != nil {
			customValue.MetadataDoubleValue = NewMetadataDoubleValue(*v.DoubleValue)
		} else if v.ByteValue != nil {
			asJSON, err := json.Marshal(v.ByteValue)
			if err != nil {
				return nil, err
			}
			b64 := base64.StdEncoding.EncodeToString(asJSON)
			customValue.MetadataStructValue = NewMetadataStructValue(b64)
		} else {
			glog.Warningf("metadataType not found for %s: %v", v.Name, v)
			continue
		}

		data[v.Name] = customValue
	}

	return data, nil
}

func MapEmbedMDDescription(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "description" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDOwner(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "owner" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDAuthor(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "author" {
			return v.StringValue
		}
	}

	return nil
}

func decodeStruct(encodedStr string) (*structpb.Struct, error) {
	if !strings.HasPrefix(encodedStr, mlmdStructPrefix) {
		return nil, fmt.Errorf("invalid format: missing '%s' prefix", mlmdStructPrefix)
	}

	base64Str := strings.TrimPrefix(encodedStr, mlmdStructPrefix)
	binaryData, err := base64.StdEncoding.DecodeString(base64Str)
	if err != nil {
		return nil, fmt.Errorf("failed to decode base64 string: %w", err)
	}

	var structValue structpb.Struct
	if err := proto.Unmarshal(binaryData, &structValue); err != nil {
		return nil, fmt.Errorf("failed to unmarshal binary data to proto struct: %w", err)
	}

	return &structValue, nil
}

func convertStructToStringSlice(source *structpb.Struct, key string) []string {
	values := source.Fields[key].GetListValue().Values
	valuesSlice := []string{}
	for _, v := range values {
		valuesSlice = append(valuesSlice, v.GetStringValue())
	}

	return valuesSlice
}

func MapEmbedMDPropertyLanguage(source *[]models.Properties) []string {
	for _, v := range *source {
		if v.Name == "language" {
			langs := v.StringValue
			if langs == nil {
				return []string{}
			}

			decodedStruct, err := decodeStruct(*langs)
			if err != nil {
				return []string{}
			}

			return convertStructToStringSlice(decodedStruct, "language")
		}
	}

	return nil
}

// findPropertyByName returns the property with the given name, or nil if not found
func findPropertyByName(source *[]models.Properties, propertyName string) *models.Properties {
	if source == nil {
		return nil
	}

	for _, v := range *source {
		if v.Name == propertyName {
			return &v
		}
	}

	return nil
}

func MapEmbedMDPropertyLibraryName(source *[]models.Properties) *string {
	if v := findPropertyByName(source, "library_name"); v != nil {
		return v.StringValue
	}
	return nil
}

func MapEmbedMDPropertyLicenseLink(source *[]models.Properties) *string {
	if v := findPropertyByName(source, "license_link"); v != nil {
		return v.StringValue
	}
	return nil
}

func MapEmbedMDPropertyLicense(source *[]models.Properties) *string {
	if v := findPropertyByName(source, "license"); v != nil {
		return v.StringValue
	}
	return nil
}

func MapEmbedMDPropertyLogo(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "logo" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyMaturity(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "maturity" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyProvider(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "provider" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyReadme(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "readme" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyTasks(source *[]models.Properties) []string {
	for _, v := range *source {
		if v.Name == "tasks" {
			tasks := v.StringValue

			if tasks == nil {
				return []string{}
			}

			decodedStruct, err := decodeStruct(*tasks)
			if err != nil {
				return []string{}
			}

			return convertStructToStringSlice(decodedStruct, "tasks")
		}
	}

	return nil
}

func MapEmbedMDStateRegisteredModel(source *[]models.Properties) (*openapi.RegisteredModelState, error) {
	for _, v := range *source {
		if v.Name == "state" {
			if v.StringValue == nil {
				return nil, fmt.Errorf("%w: state is required", api.ErrBadRequest)
			}

			registeredModelState, err := openapi.NewRegisteredModelStateFromValue(*v.StringValue)
			if err != nil {
				return nil, err
			}

			return registeredModelState, nil
		}
	}

	return nil, nil
}

func MapEmbedMDStateModelVersion(source *[]models.Properties) (*openapi.ModelVersionState, error) {
	for _, v := range *source {
		if v.Name == "state" {
			if v.StringValue == nil {
				return nil, fmt.Errorf("%w: state is required", api.ErrBadRequest)
			}

			modelVersionState, err := openapi.NewModelVersionStateFromValue(*v.StringValue)
			if err != nil {
				return nil, err
			}

			return modelVersionState, nil
		}
	}

	return nil, nil
}

func MapEmbedMDExternalIDRegisteredModel(source *models.RegisteredModelAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDNameRegisteredModel(source *models.RegisteredModelAttributes) string {
	if source.Name == nil {
		return ""
	}
	return *source.Name
}

func MapEmbedMDCreateTimeSinceEpochRegisteredModel(source *models.RegisteredModelAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochRegisteredModel(source *models.RegisteredModelAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

func MapEmbedMDNameModelVersion(source *models.ModelVersionAttributes) string {
	return *MapNameFromOwned(source.Name)
}

func MapEmbedMDExternalIDModelVersion(source *models.ModelVersionAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDCreateTimeSinceEpochModelVersion(source *models.ModelVersionAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochModelVersion(source *models.ModelVersionAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

func MapEmbedMDExternalIDServingEnvironment(source *models.ServingEnvironmentAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDNameServingEnvironment(source *models.ServingEnvironmentAttributes) string {
	if source.Name == nil {
		return ""
	}
	return *source.Name
}

func MapEmbedMDCreateTimeSinceEpochServingEnvironment(source *models.ServingEnvironmentAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochServingEnvironment(source *models.ServingEnvironmentAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

func MapEmbedMDPropertyRuntime(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "runtime" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDExternalIDInferenceService(source *models.InferenceServiceAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDPropertyDesiredStateInferenceService(source *[]models.Properties) (*openapi.InferenceServiceState, error) {
	for _, v := range *source {
		if v.Name == "desired_state" {
			if v.StringValue == nil {
				return nil, fmt.Errorf("%w: desired_state is required", api.ErrBadRequest)
			}

			inferenceServiceState, err := openapi.NewInferenceServiceStateFromValue(*v.StringValue)
			if err != nil {
				return nil, err
			}

			return inferenceServiceState, nil
		}
	}

	return nil, nil
}

func MapEmbedMDPropertyModelVersionId(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "model_version_id" {
			return Int32ToString(v.IntValue)
		}
	}

	return nil
}

func MapEmbedMDPropertyRegisteredModelId(source *[]models.Properties) string {
	for _, v := range *source {
		if v.Name == "registered_model_id" {
			result := Int32ToString(v.IntValue)
			if result == nil {
				return ""
			}
			return *result
		}
	}

	return ""
}

func MapEmbedMDPropertyServingEnvironmentId(source *[]models.Properties) string {
	for _, v := range *source {
		if v.Name == "serving_environment_id" {
			result := Int32ToString(v.IntValue)
			if result == nil {
				return ""
			}
			return *result
		}
	}

	return ""
}

func MapEmbedMDNameInferenceService(source *models.InferenceServiceAttributes) *string {
	return MapNameFromOwned(source.Name)
}

func MapEmbedMDCreateTimeSinceEpochInferenceService(source *models.InferenceServiceAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochInferenceService(source *models.InferenceServiceAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

func MapEmbedMDNameModelArtifact(source *models.ModelArtifactAttributes) *string {
	return MapNameFromOwned(source.Name)
}

func MapEmbedMDURIModelArtifact(source *models.ModelArtifactAttributes) *string {
	return source.URI
}

func MapEmbedMDArtifactTypeModelArtifact(source *models.ModelArtifactAttributes) *string {
	return new("model-artifact")
}

func MapEmbedMDPropertyModelFormatName(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "model_format_name" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyModelFormatVersion(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "model_format_version" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyStorageKey(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "storage_key" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyStoragePath(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "storage_path" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyServiceAccountName(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "service_account_name" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyModelSourceKind(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "model_source_kind" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyModelSourceClass(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "model_source_class" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyModelSourceGroup(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "model_source_group" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyModelSourceId(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "model_source_id" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyModelSourceName(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "model_source_name" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDExternalIDModelArtifact(source *models.ModelArtifactAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDCreateTimeSinceEpochModelArtifact(source *models.ModelArtifactAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochModelArtifact(source *models.ModelArtifactAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

func MapEmbedMDStateModelArtifact(source *models.ModelArtifactAttributes) (*openapi.ArtifactState, error) {
	if source.State == nil {
		return nil, nil
	}

	return openapi.NewArtifactStateFromValue(*source.State)
}

func MapEmbedMDURIDocArtifact(source *models.DocArtifactAttributes) *string {
	return source.URI
}

func MapEmbedMDArtifactTypeDocArtifact(source *models.DocArtifactAttributes) *string {
	return new("doc-artifact")
}

func MapEmbedMDExternalIDDocArtifact(source *models.DocArtifactAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDNameDocArtifact(source *models.DocArtifactAttributes) *string {
	return MapNameFromOwned(source.Name)
}

func MapEmbedMDCreateTimeSinceEpochDocArtifact(source *models.DocArtifactAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochDocArtifact(source *models.DocArtifactAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

func MapEmbedMDStateDocArtifact(source *models.DocArtifactAttributes) (*openapi.ArtifactState, error) {
	if source.State == nil {
		return nil, nil
	}

	return openapi.NewArtifactStateFromValue(*source.State)
}

func MapEmbedMDExternalIDServeModel(source *models.ServeModelAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDNameServeModel(source *models.ServeModelAttributes) *string {
	return MapNameFromOwned(source.Name)
}

func MapEmbedMDLastKnownStateServeModel(source *models.ServeModelAttributes) (*openapi.ExecutionState, error) {
	if source.LastKnownState == nil {
		return nil, nil
	}

	return openapi.NewExecutionStateFromValue(*source.LastKnownState)
}

func MapEmbedMDCreateTimeSinceEpochServeModel(source *models.ServeModelAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochServeModel(source *models.ServeModelAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

func MapEmbedMDPropertyModelVersionIdServeModel(source *[]models.Properties) (string, error) {
	modelVersionId := MapEmbedMDPropertyModelVersionId(source)

	if modelVersionId == nil {
		return "", fmt.Errorf("model version id is required")
	}

	return *modelVersionId, nil
}

// Experiment mapping functions
func MapEmbedMDStateExperiment(source *[]models.Properties) (*openapi.ExperimentState, error) {
	for _, v := range *source {
		if v.Name == "state" {
			if v.StringValue == nil {
				return nil, fmt.Errorf("%w: state is required", api.ErrBadRequest)
			}

			experimentState, err := openapi.NewExperimentStateFromValue(*v.StringValue)
			if err != nil {
				return nil, err
			}

			return experimentState, nil
		}
	}

	return nil, nil
}

func MapEmbedMDExternalIDExperiment(source *models.ExperimentAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDNameExperiment(source *models.ExperimentAttributes) string {
	if source.Name == nil {
		return ""
	}
	return *source.Name
}

func MapEmbedMDCreateTimeSinceEpochExperiment(source *models.ExperimentAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochExperiment(source *models.ExperimentAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

// ExperimentRun mapping functions
func MapEmbedMDStateExperimentRun(source *[]models.Properties) (*openapi.ExperimentRunState, error) {
	for _, v := range *source {
		if v.Name == "state" {
			if v.StringValue == nil {
				return nil, fmt.Errorf("%w: state is required", api.ErrBadRequest)
			}

			experimentRunState, err := openapi.NewExperimentRunStateFromValue(*v.StringValue)
			if err != nil {
				return nil, err
			}

			return experimentRunState, nil
		}
	}

	return nil, nil
}

func MapEmbedMDPropertyStatusExperimentRun(source *[]models.Properties) (*openapi.ExperimentRunStatus, error) {
	for _, v := range *source {
		if v.Name == "status" {
			if v.StringValue == nil {
				return nil, fmt.Errorf("%w: status is required", api.ErrBadRequest)
			}

			experimentRunStatus, err := openapi.NewExperimentRunStatusFromValue(*v.StringValue)
			if err != nil {
				return nil, err
			}

			return experimentRunStatus, nil
		}
	}

	return nil, nil
}

func MapEmbedMDPropertyStartTimeSinceEpochExperimentRun(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "start_time_since_epoch" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyEndTimeSinceEpochExperimentRun(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "end_time_since_epoch" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyExperimentIdExperimentRun(source *[]models.Properties) (string, error) {
	for _, v := range *source {
		if v.Name == "experiment_id" {
			result := Int32ToString(v.IntValue)
			if result == nil {
				return "", fmt.Errorf("experiment id is required")
			}
			return *result, nil
		}
	}

	return "", fmt.Errorf("experiment id is required")
}

func MapEmbedMDExternalIDExperimentRun(source *models.ExperimentRunAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDNameExperimentRun(source *models.ExperimentRunAttributes) *string {
	return MapNameFromOwned(source.Name)
}

func MapEmbedMDCreateTimeSinceEpochExperimentRun(source *models.ExperimentRunAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochExperimentRun(source *models.ExperimentRunAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

// DataSet property mapping functions
func MapEmbedMDPropertyDigest(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "digest" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertySourceType(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "source_type" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertySource(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "source" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertySchema(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "schema" {
			return v.StringValue
		}
	}

	return nil
}

func MapEmbedMDPropertyProfile(source *[]models.Properties) *string {
	for _, v := range *source {
		if v.Name == "profile" {
			return v.StringValue
		}
	}

	return nil
}

// DataSet mapping functions
func MapEmbedMDURIDataSet(source *models.DataSetAttributes) *string {
	return source.URI
}

func MapEmbedMDArtifactTypeDataSet(source *models.DataSetAttributes) *string {
	return new("dataset-artifact")
}

func MapEmbedMDExternalIDDataSet(source *models.DataSetAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDNameDataSet(source *models.DataSetAttributes) *string {
	return MapNameFromOwned(source.Name)
}

func MapEmbedMDCreateTimeSinceEpochDataSet(source *models.DataSetAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochDataSet(source *models.DataSetAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

func MapEmbedMDStateDataSet(source *models.DataSetAttributes) (*openapi.ArtifactState, error) {
	if source.State == nil {
		return nil, nil
	}

	return openapi.NewArtifactStateFromValue(*source.State)
}

// Metric mapping functions
func MapEmbedMDArtifactTypeMetric(source *models.MetricAttributes) *string {
	return new("metric")
}

func MapEmbedMDExternalIDMetric(source *models.MetricAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDNameMetric(source *models.MetricAttributes) *string {
	return MapNameFromOwned(source.Name)
}

func MapEmbedMDCreateTimeSinceEpochMetric(source *models.MetricAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochMetric(source *models.MetricAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

func MapEmbedMDStateMetric(source *models.MetricAttributes) (*openapi.ArtifactState, error) {
	if source.State == nil {
		return nil, nil
	}

	return openapi.NewArtifactStateFromValue(*source.State)
}

// Metric property mapping functions
func MapEmbedMDPropertyValueMetric(source *[]models.Properties) *float64 {
	if v := findPropertyByName(source, "value"); v != nil {
		return v.DoubleValue
	}
	return nil
}

func MapEmbedMDPropertyTimestampMetric(source *[]models.Properties) *string {
	if v := findPropertyByName(source, "timestamp"); v != nil {
		return v.StringValue
	}
	return nil
}

func MapEmbedMDPropertyStepMetric(source *[]models.Properties) *int64 {
	for _, v := range *source {
		if v.Name == "step" {
			if v.IntValue != nil {
				int64Value := int64(*v.IntValue)
				return &int64Value
			}
		}
	}

	return nil
}

// Parameter property mapping functions
func MapEmbedMDPropertyValueParameter(source *[]models.Properties) *string {
	if v := findPropertyByName(source, "value"); v != nil {
		return v.StringValue
	}
	return nil
}

func MapEmbedMDPropertyParameterTypeParameter(source *[]models.Properties) (*openapi.ParameterType, error) {
	for _, v := range *source {
		if v.Name == "parameter_type" {
			if v.StringValue == nil {
				return nil, fmt.Errorf("%w: parameter_type is required", api.ErrBadRequest)
			}

			parameterType, err := openapi.NewParameterTypeFromValue(*v.StringValue)
			if err != nil {
				return nil, err
			}

			return parameterType, nil
		}
	}

	return nil, nil
}

// Parameter mapping functions
func MapEmbedMDArtifactTypeParameter(source *models.ParameterAttributes) *string {
	return new("parameter")
}

func MapEmbedMDExternalIDParameter(source *models.ParameterAttributes) *string {
	return source.ExternalID
}

func MapEmbedMDNameParameter(source *models.ParameterAttributes) *string {
	return MapNameFromOwned(source.Name)
}

func MapEmbedMDCreateTimeSinceEpochParameter(source *models.ParameterAttributes) *string {
	return Int64ToString(source.CreateTimeSinceEpoch)
}

func MapEmbedMDLastUpdateTimeSinceEpochParameter(source *models.ParameterAttributes) *string {
	return Int64ToString(source.LastUpdateTimeSinceEpoch)
}

func MapEmbedMDStateParameter(source *models.ParameterAttributes) (*openapi.ArtifactState, error) {
	if source.State == nil {
		return nil, nil
	}

	return openapi.NewArtifactStateFromValue(*source.State)
}

func MapEmbedMDExperimentId(source *[]models.Properties) *string {
	if v := findPropertyByName(source, "experiment_id"); v != nil {
		return Int32ToString(v.IntValue)
	}
	return nil
}

func MapEmbedMDExperimentRunId(source *[]models.Properties) *string {
	if v := findPropertyByName(source, "experiment_run_id"); v != nil {
		return Int32ToString(v.IntValue)
	}
	return nil
}
