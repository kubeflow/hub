import React from 'react';
import {
  Breadcrumb,
  BreadcrumbItem,
  Form,
  FormGroup,
  FormSection,
  PageSection,
  Spinner,
  Stack,
  StackItem,
} from '@patternfly/react-core';
import spacing from '@patternfly/react-styles/css/utilities/Spacing/spacing';
import { useParams, useNavigate } from 'react-router';
import { Link } from 'react-router-dom';
import { ApplicationsPage } from 'mod-arch-shared';
import { useThemeContext } from 'mod-arch-kubeflow';
import {
  modelRegistryUrl,
  modelVersionUrl,
  registeredModelUrl,
} from '~/app/pages/modelRegistry/screens/routeUtils';
import { RegistrationMode } from '~/app/pages/modelRegistry/screens/const';
import { ModelTransferJobUploadIntent } from '~/app/types';
import { useCheckNamespaceRegistryAccess } from '~/app/hooks/useCheckNamespaceRegistryAccess';
import { useModelRegistryNamespace } from '~/app/hooks/useModelRegistryNamespace';
import useRegisteredModels from '~/app/hooks/useRegisteredModels';
import { filterLiveModels } from '~/app/utils';
import { ModelRegistryContext } from '~/app/context/ModelRegistryContext';
import { AppContext } from '~/app/context/AppContext';
import { TransferJobNotificationsContext } from '~/app/context/TransferJobNotificationsContext';
import { useRegisterVersionData } from './useRegisterModelData';
import { isRegisterVersionSubmitDisabled, registerVersion, registerViaTransferJob } from './utils';
import RegistrationCommonFormSections from './RegistrationCommonFormSections';
import PrefilledModelRegistryField from './PrefilledModelRegistryField';
import RegistrationFormFooter from './RegistrationFormFooter';
import type { RegistrationInlineAlert } from './RegistrationFormFooter';
import RegisteredModelSelector from './RegisteredModelSelector';
import { usePrefillRegisterVersionFields } from './usePrefillRegisterVersionFields';
import { SubmitLabel, RegistrationErrorType } from './const';
import { useRegistrationNotification } from './useRegistrationNotification';

const RegisterVersion: React.FC = () => {
  const { modelRegistry: mrName, registeredModelId: prefilledRegisteredModelId } = useParams();
  const registryNamespace = useModelRegistryNamespace();
  const navigate = useNavigate();
  const { apiState } = React.useContext(ModelRegistryContext);
  const { user } = React.useContext(AppContext);
  const { watchJob } = React.useContext(TransferJobNotificationsContext);
  const { isMUITheme } = useThemeContext();
  const author = user.userId || '';
  const [isSubmitting, setIsSubmitting] = React.useState(false);
  const [formData, setData] = useRegisterVersionData(prefilledRegisteredModelId);
  const {
    hasAccess: namespaceHasAccess,
    isLoading: isNamespaceAccessLoading,
    error: namespaceAccessError,
    cannotCheck: namespaceCannotCheck,
  } = useCheckNamespaceRegistryAccess(mrName, registryNamespace, formData.namespace);
  const [submitError, setSubmitError] = React.useState<Error | undefined>(undefined);
  const [submittedVersionName, setSubmittedVersionName] = React.useState<string>('');
  const [registrationErrorType, setRegistrationErrorType] = React.useState<string | undefined>(
    undefined,
  );
  const [inlineAlert, setInlineAlert] = React.useState<RegistrationInlineAlert | undefined>(
    undefined,
  );
  const registrationNotification = useRegistrationNotification(setInlineAlert);

  const { registeredModelId } = formData;

  const [allRegisteredModels, loadedRegisteredModels, loadRegisteredModelsError] =
    useRegisteredModels();
  const liveRegisteredModels = filterLiveModels(allRegisteredModels.items);
  const registeredModel = liveRegisteredModels.find(({ id }) => id === registeredModelId);

  const { loadedPrefillData, loadPrefillDataError, latestVersion, setField } =
    usePrefillRegisterVersionFields({
      registeredModel,
      setData,
    });

  const isSubmitDisabled =
    isSubmitting ||
    !registeredModel ||
    !loadedPrefillData ||
    isRegisterVersionSubmitDisabled(formData, namespaceHasAccess, isNamespaceAccessLoading);

  const handleSubmit = async () => {
    if (!registeredModel || isSubmitDisabled) {
      return;
    }
    setIsSubmitting(true);
    setSubmitError(undefined);
    setInlineAlert(undefined);

    const versionModelName = `${registeredModel.name} / ${formData.versionName}`;
    const toastParams = { versionModelName, mrName: mrName ?? '' };

    // Branch based on registration mode
    if (formData.registrationMode === RegistrationMode.RegisterAndStore) {
      const { transferJob, error } = await registerViaTransferJob(apiState, author, {
        intent: ModelTransferJobUploadIntent.CREATE_VERSION,
        formData,
        registeredModel,
      });

      if (transferJob) {
        registrationNotification.showRegisterAndStoreStarted(toastParams);
        watchJob({
          jobName: transferJob.name,
          jobNamespace: transferJob.namespace,
          registryName: mrName ?? '',
          displayParams: toastParams,
        });
        navigate(registeredModelUrl(registeredModel.id, mrName));
      } else if (error) {
        setIsSubmitting(false);
        setRegistrationErrorType(RegistrationErrorType.TRANSFER_JOB);
        setSubmitError(error);
        registrationNotification.showRegisterAndStoreError(toastParams);
      }
    } else {
      const {
        data: { modelVersion, modelArtifact },
        errors,
      } = await registerVersion(apiState, registeredModel, formData, author);

      if (modelVersion && modelArtifact) {
        navigate(modelVersionUrl(modelVersion.id, registeredModel.id, mrName));
      } else if (Object.keys(errors).length > 0) {
        const resourceName = Object.keys(errors)[0];
        setSubmittedVersionName(formData.versionName);
        setRegistrationErrorType(resourceName);
        setSubmitError(errors[resourceName]);
        setIsSubmitting(false);
      }
    }
  };

  const onCancel = () =>
    navigate(
      prefilledRegisteredModelId && registeredModel
        ? registeredModelUrl(registeredModel.id, mrName)
        : modelRegistryUrl(mrName),
    );

  return (
    <ApplicationsPage
      title="Register new version"
      description="Register a latest version to the model you selected below."
      breadcrumb={
        <Breadcrumb>
          <BreadcrumbItem
            render={() => <Link to={modelRegistryUrl(mrName)}>Model registry - {mrName}</Link>}
          />
          {prefilledRegisteredModelId && registeredModel && (
            <BreadcrumbItem
              render={() => (
                <Link to={registeredModelUrl(registeredModel.id, mrName)}>
                  {registeredModel.name}
                </Link>
              )}
            />
          )}
          <BreadcrumbItem>Register new version</BreadcrumbItem>
        </Breadcrumb>
      }
      loadError={loadRegisteredModelsError || loadPrefillDataError}
      // Data for prefilling is refetched when the model selection changes, so we don't handle its loaded state here.
      // Instead we show a spinner in RegisteredModelSelector after that selection changes.
      loaded={loadedRegisteredModels}
      empty={false}
    >
      <PageSection hasBodyWrapper={false} isFilled>
        <Form isWidthLimited>
          <FormSection className="pf-v6-u-pb-xs">
            <PrefilledModelRegistryField mrName={mrName} />
          </FormSection>
          <FormSection className="pf-v6-u-pb-xl">
            <FormGroup
              id="registered-model-container"
              isRequired
              fieldId="model-name"
              labelHelp={
                !loadedPrefillData ? <Spinner size="sm" className={spacing.mlMd} /> : undefined
              }
            >
              <RegisteredModelSelector
                registeredModels={liveRegisteredModels}
                registeredModelId={registeredModelId}
                setRegisteredModelId={(id) => setField('registeredModelId', id)}
                isDisabled={!!prefilledRegisteredModelId}
              />
            </FormGroup>
          </FormSection>
          <Stack hasGutter>
            <StackItem>
              <RegistrationCommonFormSections
                formData={formData}
                setData={setField}
                isFirstVersion={false}
                latestVersion={latestVersion}
                namespaceHasAccess={namespaceHasAccess}
                isNamespaceAccessLoading={isNamespaceAccessLoading}
                namespaceAccessError={namespaceAccessError}
                namespaceCannotCheck={namespaceCannotCheck}
                registryName={mrName}
              />
            </StackItem>
          </Stack>
        </Form>
      </PageSection>
      <RegistrationFormFooter
        submitLabel={SubmitLabel.REGISTER_VERSION}
        registrationErrorType={registrationErrorType}
        submitError={submitError}
        isSubmitDisabled={isSubmitDisabled}
        isSubmitting={isSubmitting}
        onSubmit={handleSubmit}
        onCancel={onCancel}
        versionName={submittedVersionName}
        inlineAlert={!isMUITheme ? inlineAlert : undefined}
      />
    </ApplicationsPage>
  );
};

export default RegisterVersion;
