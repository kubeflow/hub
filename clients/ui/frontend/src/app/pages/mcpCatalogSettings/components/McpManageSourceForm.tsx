import * as React from 'react';
import { FormGroup, Checkbox, Stack, StackItem } from '@patternfly/react-core';
import { isEqual } from 'lodash-es';
import { useNavigate } from 'react-router-dom';
import FormSection from '~/app/pages/modelRegistry/components/pf-overrides/FormSection';
import { ManageSourceFormLayout } from '~/app/shared/catalogSettings';
import { mcpCatalogSettingsUrl } from '~/app/routes/mcpCatalogSettings/mcpCatalogSettings';
import { isMcpFormValid } from '~/app/pages/mcpCatalogSettings/utils/validation';
import { useManageMcpSourceData } from '~/app/pages/mcpCatalogSettings/useManageMcpSourceData';
import { useMcpSourcePreview } from '~/app/pages/mcpCatalogSettings/useMcpSourcePreview';
import { useNotification } from '~/app/hooks/useNotification';
import {
  MCP_FORM_LABELS,
  MCP_DESCRIPTION_TEXT,
  MCP_ERROR_MESSAGES,
} from '~/app/pages/mcpCatalogSettings/constants';
import { McpCatalogSettingsContext } from '~/app/context/mcpCatalogSettings/McpCatalogSettingsContext';
import {
  mcpSourceConfigToFormData,
  getMcpPayloadForConfig,
  transformMcpFormDataToConfig,
} from '~/app/pages/mcpCatalogSettings/utils/mcpCatalogSettingsUtils';
import { McpCatalogSourceConfig } from '~/app/mcpServerCatalogTypes';
import McpSourceDetailsSection from './McpSourceDetailsSection';
import McpYamlSection from './McpYamlSection';
import McpServerFiltersSection from './McpServerFiltersSection';
import McpPreviewPanel from './McpPreviewPanel';
import McpManageSourceFormFooter from './McpManageSourceFormFooter';

type McpManageSourceFormProps = {
  existingSourceConfig?: McpCatalogSourceConfig;
  isEditMode: boolean;
  onToggleExpectedFormatDrawer?: () => void;
};

const McpManageSourceForm: React.FC<McpManageSourceFormProps> = ({
  existingSourceConfig,
  isEditMode,
  onToggleExpectedFormatDrawer,
}) => {
  const navigate = useNavigate();
  const existingData = existingSourceConfig
    ? mcpSourceConfigToFormData(existingSourceConfig)
    : undefined;
  const [formData, setData] = useManageMcpSourceData(existingData);
  const [isSubmitting, setIsSubmitting] = React.useState(false);
  const [submitError, setSubmitError] = React.useState<Error | undefined>(undefined);
  const { apiState, refreshMcpCatalogSourceConfigs, refreshMcpCatalogSources } =
    React.useContext(McpCatalogSettingsContext);

  const initialFormData = React.useRef(formData);
  const isUnchanged = isEditMode && isEqual(formData, initialFormData.current);

  const notification = useNotification();

  const preview = useMcpSourcePreview({
    formData,
    existingSourceConfig,
    apiState,
    isEditMode,
  });

  const isFormComplete = isMcpFormValid(formData);

  const handleSubmit = async () => {
    if (!apiState.apiAvailable) {
      setSubmitError(new Error('API is not available'));
      return;
    }
    if (isUnchanged) {
      return;
    }
    setIsSubmitting(true);
    setSubmitError(undefined);

    try {
      const sourceConfig = transformMcpFormDataToConfig(formData, existingSourceConfig);
      const payload = getMcpPayloadForConfig(sourceConfig, isEditMode);
      if (isEditMode) {
        await apiState.api.updateMcpCatalogSourceConfig({}, formData.id, payload);
        try {
          await apiState.api.clearMcpCatalogSourceStatus({}, formData.id);
        } catch {
          notification.warning(
            'Source saved, but status reset failed',
            'Configuration changes were saved, but the previous source status could not be cleared. The displayed status may still reflect the previous configuration.',
          );
        }
      } else {
        await apiState.api.createMcpCatalogSourceConfig({}, payload);
      }

      refreshMcpCatalogSourceConfigs();
      refreshMcpCatalogSources();
      navigate(mcpCatalogSettingsUrl());
    } catch (error) {
      setSubmitError(error instanceof Error ? error : new Error(MCP_ERROR_MESSAGES.SAVE_FAILED));
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleCancel = () => {
    navigate(mcpCatalogSettingsUrl());
  };

  return (
    <ManageSourceFormLayout
      previewPanel={<McpPreviewPanel preview={preview} />}
      footer={
        <McpManageSourceFormFooter
          submitLabel={isEditMode ? 'Save' : 'Add'}
          submitError={submitError}
          isSubmitDisabled={!isFormComplete || isSubmitting || isUnchanged}
          isSubmitting={isSubmitting}
          onSubmit={handleSubmit}
          onCancel={handleCancel}
          isPreviewDisabled={!preview.canPreview}
          isPreviewLoading={preview.previewState.isLoadingInitial}
          onPreview={preview.handlePreview}
        />
      }
    >
      <Stack hasGutter>
        <StackItem>
          <McpSourceDetailsSection
            formData={formData}
            setData={setData}
            isEditMode={isEditMode}
            existingSourceConfig={existingSourceConfig}
            serverCount={preview.previewState.summary?.totalAssets}
          />
        </StackItem>

        {!formData.isDefault && (
          <StackItem>
            <McpYamlSection
              formData={formData}
              setData={setData}
              onToggleExpectedFormatDrawer={onToggleExpectedFormatDrawer}
            />
          </StackItem>
        )}

        <StackItem>
          <McpServerFiltersSection
            formData={formData}
            setData={setData}
            isDefaultExpanded={
              existingData?.isDefault ||
              !!existingData?.includedServers ||
              !!existingData?.excludedServers
            }
          />
        </StackItem>

        <StackItem>
          <FormSection>
            <FormGroup fieldId="mcp-enable-source">
              <Checkbox
                label={
                  <span className="pf-v6-c-form__label-text">{MCP_FORM_LABELS.ENABLE_SOURCE}</span>
                }
                id="mcp-enable-source"
                name="mcp-enable-source"
                data-testid="mcp-enable-source-checkbox"
                description={MCP_DESCRIPTION_TEXT.ENABLE_SOURCE}
                isChecked={formData.enabled}
                onChange={(_event, checked) => setData('enabled', checked)}
              />
            </FormGroup>
          </FormSection>
        </StackItem>
      </Stack>
    </ManageSourceFormLayout>
  );
};

export default McpManageSourceForm;
