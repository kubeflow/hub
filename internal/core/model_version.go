package core

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/golang/glog"
	"github.com/kubeflow/hub/internal/platform/apiutils"
	"github.com/kubeflow/hub/internal/converter"
	"github.com/kubeflow/hub/internal/db/models"
	"github.com/kubeflow/hub/pkg/api"
	"github.com/kubeflow/hub/pkg/openapi"
	"gorm.io/gorm"
)

func (b *ModelRegistryService) UpsertModelVersion(modelVersion *openapi.ModelVersion, registeredModelId *string) (*openapi.ModelVersion, error) {
	if modelVersion == nil {
		return nil, fmt.Errorf("invalid model version pointer, cannot be nil: %w", api.ErrBadRequest)
	}

	if modelVersion.Id != nil {
		existing, err := b.GetModelVersionById(*modelVersion.Id)
		if err != nil {
			return nil, err
		}

		withNotEditable, err := b.mapper.UpdateExistingModelVersion(converter.NewOpenapiUpdateWrapper(existing, modelVersion))
		if err != nil {
			return nil, fmt.Errorf("%v: %w", err, api.ErrBadRequest)
		}

		// Handle CustomProperties preservation for partial updates
		// If the update didn't specify CustomProperties (nil), preserve existing ones
		if modelVersion.CustomProperties == nil && existing.CustomProperties != nil {
			withNotEditable.CustomProperties = existing.CustomProperties
		}

		modelVersion = &withNotEditable
	}

	if registeredModelId != nil {
		if _, err := b.GetRegisteredModelById(*registeredModelId); err != nil {
			return nil, err
		}
		modelVersion.RegisteredModelId = *registeredModelId
	}

	model, err := b.mapper.MapFromModelVersion(modelVersion, registeredModelId)
	if err != nil {
		return nil, fmt.Errorf("%v: %w", err, api.ErrBadRequest)
	}

	savedModel, err := b.modelVersionRepository.Save(model)
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, fmt.Errorf("model version with name %s already exists: %w", modelVersion.Name, api.ErrConflict)
		}

		return nil, err
	}

	toReturn, err := b.mapper.MapToModelVersion(savedModel)
	if err != nil {
		return nil, fmt.Errorf("%v: %w", err, api.ErrBadRequest)
	}

	return toReturn, nil
}

func (b *ModelRegistryService) GetModelVersionById(id string) (*openapi.ModelVersion, error) {
	glog.Infof("Getting ModelVersion by id %s", id)

	convertedId, err := apiutils.ValidateIDAsInt32(id, "model version")
	if err != nil {
		return nil, err
	}

	model, err := b.modelVersionRepository.GetByID(convertedId)
	if err != nil {
		return nil, fmt.Errorf("no model version found for id %s: %w", id, api.ErrNotFound)
	}

	toReturn, err := b.mapper.MapToModelVersion(model)
	if err != nil {
		return nil, fmt.Errorf("%v: %w", err, api.ErrBadRequest)
	}

	return toReturn, nil
}

func (b *ModelRegistryService) GetModelVersionByInferenceService(inferenceServiceId string) (*openapi.ModelVersion, error) {
	convertedId, err := apiutils.ValidateIDAsInt32(inferenceServiceId, "inference service")
	if err != nil {
		return nil, err
	}

	infSvc, err := b.inferenceServiceRepository.GetByID(convertedId)
	if err != nil {
		return nil, fmt.Errorf("no inference service found for id %s: %w", inferenceServiceId, api.ErrNotFound)
	}

	infSvcProps := infSvc.GetProperties()

	if infSvcProps == nil {
		return nil, fmt.Errorf("no registered model found for inference service")
	}

	modelVersionID := int32(0)

	for _, prop := range *infSvcProps {
		if prop.Name == "model_version_id" {
			modelVersionID = *prop.IntValue
			break
		}
	}

	if modelVersionID != 0 {
		return b.GetModelVersionById(strconv.Itoa(int(modelVersionID)))
	}

	registeredModelID := ""

	for _, prop := range *infSvcProps {
		if prop.Name == "registered_model_id" {
			registeredModelID = strconv.Itoa(int(*prop.IntValue))
			break
		}
	}
	// modelVersionId: ID of the ModelVersion to serve. If it's unspecified, then the latest ModelVersion by creation order will be served.
	orderByCreateTime := "CREATE_TIME"
	sortOrderDesc := "DESC"
	versions, err := b.GetModelVersions(api.ListOptions{OrderBy: &orderByCreateTime, SortOrder: &sortOrderDesc}, &registeredModelID)
	if err != nil {
		return nil, err
	}

	if len(versions.Items) == 0 {
		return nil, fmt.Errorf("no model versions found for id %s: %w", inferenceServiceId, api.ErrNotFound)
	}

	return &versions.Items[0], nil
}

func (b *ModelRegistryService) GetModelVersionByParams(name *string, parentResourceId *string, externalId *string) (*openapi.ModelVersion, error) {
	if (name == nil || parentResourceId == nil) && externalId == nil {
		return nil, fmt.Errorf("invalid parameters call, supply either (name and parentResourceId), or externalId: %w", api.ErrBadRequest)
	}

	var parentResourceID *int32
	if parentResourceId != nil {
		var err error
		parentResourceID, err = apiutils.ValidateIDAsInt32Ptr(parentResourceId, "registered model")
		if err != nil {
			return nil, err
		}
	}

	versionsList, err := b.modelVersionRepository.List(models.ModelVersionListOptions{
		Name:             name,
		ExternalID:       externalId,
		ParentResourceID: parentResourceID,
	})
	if err != nil {
		return nil, err
	}

	if len(versionsList.Items) > 1 {
		return nil, fmt.Errorf("multiple model versions found for name=%v, parentResourceId=%v, externalId=%v: %w", apiutils.ZeroIfNil(name), apiutils.ZeroIfNil(parentResourceId), apiutils.ZeroIfNil(externalId), api.ErrNotFound)
	}

	if len(versionsList.Items) == 0 {
		return nil, fmt.Errorf("no model versions found for name=%v, parentResourceId=%v, externalId=%v: %w", apiutils.ZeroIfNil(name), apiutils.ZeroIfNil(parentResourceId), apiutils.ZeroIfNil(externalId), api.ErrNotFound)
	}

	toReturn, err := b.mapper.MapToModelVersion(versionsList.Items[0])
	if err != nil {
		return nil, fmt.Errorf("%v: %w", err, api.ErrBadRequest)
	}

	return toReturn, nil
}

func (b *ModelRegistryService) GetModelVersions(listOptions api.ListOptions, registeredModelId *string) (*openapi.ModelVersionList, error) {
	var parentResourceID *int32

	if registeredModelId != nil {
		var err error
		parentResourceID, err = apiutils.ValidateIDAsInt32Ptr(registeredModelId, "registered model")
		if err != nil {
			return nil, err
		}
	}

	versionsList, err := b.modelVersionRepository.List(models.ModelVersionListOptions{
		Pagination: models.Pagination{
			PageSize:      listOptions.PageSize,
			OrderBy:       listOptions.OrderBy,
			SortOrder:     listOptions.SortOrder,
			NextPageToken: listOptions.NextPageToken,
			FilterQuery:   listOptions.FilterQuery,
		},
		ParentResourceID: parentResourceID,
	})
	if err != nil {
		return nil, err
	}

	modelVersionList := &openapi.ModelVersionList{
		Items: []openapi.ModelVersion{},
	}

	for _, model := range versionsList.Items {
		modelVersion, err := b.mapper.MapToModelVersion(model)
		if err != nil {
			return nil, fmt.Errorf("%v: %w", err, api.ErrBadRequest)
		}
		modelVersionList.Items = append(modelVersionList.Items, *modelVersion)
	}

	modelVersionList.NextPageToken = versionsList.NextPageToken
	modelVersionList.PageSize = versionsList.PageSize
	modelVersionList.Size = int32(versionsList.Size)

	return modelVersionList, nil
}
