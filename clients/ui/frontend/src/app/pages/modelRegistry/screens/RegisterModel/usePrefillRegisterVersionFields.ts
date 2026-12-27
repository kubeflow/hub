import React from 'react';
import { UpdateObjectAtPropAndValue } from 'mod-arch-shared';
import { RegisteredModel, ModelVersion, ModelArtifact } from '~/app/types';
import { filterLiveVersions, getLastCreatedItem, uriToStorageFields } from '~/app/utils';
import useModelArtifactsByVersionId from '~/app/hooks/useModelArtifactsByVersionId';
import useModelVersionsByRegisteredModel from '~/app/hooks/useModelVersionsByRegisteredModel';
import { RegisterVersionFormData, ModelLocationType } from './useRegisterModelData';

type UsePrefillRegisterVersionFieldsArgs = {
  registeredModel?: RegisteredModel;
  setData: UpdateObjectAtPropAndValue<RegisterVersionFormData>;
};

type UsePrefillRegisterVersionFieldsReturnVal = {
  setField: UpdateObjectAtPropAndValue<RegisterVersionFormData>;
  loadedPrefillData: boolean;
  loadPrefillDataError?: Error;
  latestVersion?: ModelVersion;
  latestArtifact?: ModelArtifact;
};

export const usePrefillRegisterVersionFields = ({
  registeredModel,
  setData,
}: UsePrefillRegisterVersionFieldsArgs): UsePrefillRegisterVersionFieldsReturnVal => {
  const [allModelVersions, loadedModelVersions, loadModelVersionsError] =
    useModelVersionsByRegisteredModel(registeredModel?.id);
  const liveModelVersions = filterLiveVersions(allModelVersions.items);
  const latestVersion = getLastCreatedItem(liveModelVersions);

  const [modelArtifacts, loadedModelArtifacts, loadModelArtifactsError] =
    useModelArtifactsByVersionId(latestVersion?.id);
  const latestArtifact = getLastCreatedItem(modelArtifacts.items);

  // We don't care about artifact loading state if there is no version
  const isLoadingVersionOrArtifact =
    !!registeredModel && (!loadedModelVersions || (!!latestVersion && !loadedModelArtifacts));
  const errorLoadingVersionOrArtifact = loadModelVersionsError || loadModelArtifactsError;

  // An explicitly cleared field is an edit too, even when its value matches the default.
  const editedFields = React.useRef(new Set<keyof RegisterVersionFormData>());
  const setField = React.useCallback<UpdateObjectAtPropAndValue<RegisterVersionFormData>>(
    (key, value) => {
      if (key === 'registeredModelId' && registeredModel && value !== registeredModel.id) {
        editedFields.current.clear();
        setData('sourceModelFormat', '');
        setData('sourceModelFormatVersion', '');
        setData('modelLocationType', ModelLocationType.ObjectStorage);
        setData('modelLocationEndpoint', '');
        setData('modelLocationBucket', '');
        setData('modelLocationRegion', '');
        setData('modelLocationPath', '');
        setData('modelLocationURI', '');
        setData('modelLocationS3AccessKeyId', '');
        setData('modelLocationS3SecretAccessKey', '');
      }
      editedFields.current.add(key);
      setData(key, value);
    },
    [registeredModel, setData],
  );

  React.useEffect(() => {
    if (!registeredModel || isLoadingVersionOrArtifact || !latestArtifact) {
      return;
    }

    const prefill: UpdateObjectAtPropAndValue<RegisterVersionFormData> = (key, value) => {
      if (!editedFields.current.has(key)) {
        setData(key, value);
      }
    };
    prefill('sourceModelFormat', latestArtifact.modelFormatName || '');
    prefill('sourceModelFormatVersion', latestArtifact.modelFormatVersion || '');

    const storage = latestArtifact.uri && uriToStorageFields(latestArtifact.uri)?.s3Fields;
    if (storage) {
      prefill('modelLocationEndpoint', storage.endpoint);
      prefill('modelLocationBucket', storage.bucket);
      prefill('modelLocationRegion', storage.region || '');
    }
  }, [registeredModel, isLoadingVersionOrArtifact, latestArtifact, setData]);

  return {
    setField,
    loadedPrefillData: !isLoadingVersionOrArtifact,
    loadPrefillDataError: errorLoadingVersionOrArtifact,
    latestVersion,
    latestArtifact,
  };
};
