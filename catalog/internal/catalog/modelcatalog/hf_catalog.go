package modelcatalog

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang/glog"
	"github.com/kubeflow/hub/catalog/internal/catalog/basecatalog"
	catalogmodels "github.com/kubeflow/hub/catalog/internal/catalog/modelcatalog/models"
	sharedmodels "github.com/kubeflow/hub/catalog/internal/db/models"
	apimodels "github.com/kubeflow/hub/catalog/pkg/openapi"
	models "github.com/kubeflow/hub/internal/platform/db/entity"
)

const (
	defaultHuggingFaceURL = "https://huggingface.co"
	defaultAPIKeyEnvVar   = "HF_API_KEY"
	apiKeyEnvVarPrefix    = "HF_API_KEY_"
	urlKey                = "url"
	apiKeyEnvVarKey       = "apiKeyEnvVar"
	maxModelsKey          = "maxModels"
	syncIntervalKey       = "syncInterval"
	allowedOrgKey         = "allowedOrganization"

	// defaultMaxModels is the default limit for models fetched PER PATTERN.
	// This limit is applied independently to each pattern in includedModels
	// (e.g., "ibm-granite/*", "meta-llama/*") to prevent overloading the
	// Hugging Face API with too many requests and to respect rate limiting.
	//
	// Example: with maxModels=100 and 3 patterns, up to 300 models total may be fetched.
	// Set to 0 to disable the limit (not recommended for large organizations).
	defaultMaxModels = 500

	// defaultSyncInterval is the default interval for periodic syncing of models.
	// This can be overridden via the syncInterval property in the source configuration.
	// For testing, a shorter interval (e.g., "1s" or "10s") can be used to speed up tests.
	defaultSyncInterval = 24 * time.Hour
)

// ModelType represents the classification of a model based on its tasks.
type ModelType string

const (
	ModelTypeGenerative ModelType = "generative"
	ModelTypePredictive ModelType = "predictive"
	ModelTypeUnknown    ModelType = "unknown"
)

// gatedString is a custom type that can unmarshal both boolean and string values from JSON
// It converts booleans to strings (false -> "false", true -> "true")
type gatedString string

// UnmarshalJSON implements json.Unmarshaler to handle both boolean and string values
func (g *gatedString) UnmarshalJSON(data []byte) error {
	// Handle null/empty
	if len(data) == 0 || string(data) == "null" {
		*g = gatedString("")
		return nil
	}

	// Try to unmarshal as boolean first (handles true/false)
	var b bool
	if err := json.Unmarshal(data, &b); err == nil {
		*g = gatedString(strconv.FormatBool(b))
		return nil
	}

	// If not a boolean, try as string (handles quoted strings)
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("gated field must be boolean or string, got: %s", string(data))
	}
	*g = gatedString(s)
	return nil
}

// String returns the string value
func (g gatedString) String() string {
	return string(g)
}

// hfModel implements apimodels.CatalogModel and populates it from Hugging Face API data
type hfModel struct {
	apimodels.CatalogModel
}

type hfModelProvider struct {
	client         *http.Client
	sourceId       string
	apiKey         string
	baseURL        string
	includedModels []string
	filter         *ModelFilter
	// maxModels limits how many models to fetch PER PATTERN (e.g., per "org/*").
	// This is applied independently to each pattern to respect Hugging Face API rate limits.
	// A value of 0 means no limit.
	maxModels int
	// syncInterval is the interval for periodic syncing of models.
	// This can be configured via the syncInterval property in the source configuration.
	syncInterval time.Duration
	// hasOriginalKey records whether a non-empty API key was resolved at
	// construction time, before prefix validation may have cleared p.apiKey.
	// Used by refreshCredentialStatus so hasApiKey stays consistent across
	// sync ticks (a malformed key is still "key configured").
	hasOriginalKey bool
	// credOpts holds the latest credential status for this source, updated on
	// each periodic sync via refreshCredentialStatus. Included on batch-completion
	// records so the loader persists fresh hasApiKey/authenticated values.
	credOpts []basecatalog.SourceStatusOption
}

// hfModelInfo represents the structure of Hugging Face API model information
type hfModelInfo struct {
	ID          string         `json:"id"`
	Author      string         `json:"author,omitempty"`
	Sha         string         `json:"sha,omitempty"`
	CreatedAt   string         `json:"createdAt,omitempty"`
	UpdatedAt   string         `json:"lastModified,omitempty"`
	Private     bool           `json:"private,omitempty"`
	Gated       gatedString    `json:"gated,omitempty"`
	Downloads   int            `json:"downloads,omitempty"`
	Tags        []string       `json:"tags,omitempty"`
	PipelineTag string         `json:"pipeline_tag,omitempty"`
	LibraryName string         `json:"library_name,omitempty"`
	ModelID     string         `json:"modelId,omitempty"`
	Task        string         `json:"task,omitempty"`
	Siblings    []hfFile       `json:"siblings,omitempty"`
	Config      *hfConfig      `json:"config,omitempty"`
	CardData    map[string]any `json:"cardData,omitempty"`
}

type hfFile struct {
	RFileName string `json:"rfilename"`
}

type hfConfig struct {
	Architectures []string `json:"architectures,omitempty"`
	ModelType     string   `json:"model_type,omitempty"`
}

//go:embed assets/catalog_logo.svg
var catalogLogoSVG []byte

var (
	catalogModelLogo = "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(catalogLogoSVG)
)

// generativeTasks contains the set of Hugging Face task types that indicate generative models.
// These models produce novel content (text, images, audio, etc.).
var generativeTasks = map[string]bool{
	"text-generation":                true,
	"summarization":                  true,
	"translation":                    true,
	"image-text-to-text":             true,
	"audio-text-to-text":             true,
	"video-text-to-text":             true,
	"any-to-any":                     true,
	"image-to-text":                  true,
	"automatic-speech-recognition":   true,
	"text-to-image":                  true,
	"unconditional-image-generation": true,
	"image-to-image":                 true,
	"image-text-to-image":            true,
	"text-to-video":                  true,
	"image-to-video":                 true,
	"image-text-to-video":            true,
	"video-to-video":                 true,
	"text-to-3d":                     true,
	"image-to-3d":                    true,
	"text-to-speech":                 true,
	"text-to-audio":                  true,
	"audio-to-audio":                 true,
}

// predictiveTasks contains the set of Hugging Face task types that indicate predictive models.
// These models produce classifications, scores, labels, or predictions.
var predictiveTasks = map[string]bool{
	"text-classification":            true,
	"token-classification":           true,
	"image-classification":           true,
	"video-classification":           true,
	"zero-shot-classification":       true,
	"zero-shot-image-classification": true,
	"audio-classification":           true,
	"voice-activity-detection":       true,
	"question-answering":             true,
	"table-question-answering":       true,
	"document-question-answering":    true,
	"visual-question-answering":      true,
	"object-detection":               true,
	"zero-shot-object-detection":     true,
	"image-segmentation":             true,
	"mask-generation":                true,
	"depth-estimation":               true,
	"keypoint-detection":             true,
	"feature-extraction":             true,
	"image-feature-extraction":       true,
	"sentence-similarity":            true,
	"text-ranking":                   true,
	"visual-document-retrieval":      true,
	"fill-mask":                      true,
	"tabular-classification":         true,
	"tabular-regression":             true,
	"time-series-forecasting":        true,
}

// classifyModelTypeFromTasks classifies a model as generative, predictive, or unknown based on its task information.
func classifyModelTypeFromTasks(tasks []string) ModelType {
	if len(tasks) == 0 {
		return ModelTypeUnknown
	}

	hasPredictive := false

	// If model has both generative and predictive tasks, return generative
	for _, task := range tasks {
		task = strings.ToLower(strings.TrimSpace(task))
		if generativeTasks[task] {
			return ModelTypeGenerative
		} else if predictiveTasks[task] {
			hasPredictive = true
		}
	}

	if hasPredictive {
		return ModelTypePredictive
	}

	return ModelTypeUnknown
}

// populateFromHFInfo populates the hfModel's CatalogModel fields from Hugging Face API data.
// gatedAccessGranted, when non-nil, is a pre-resolved result from a prior
// checkGatedAccess call; populateFromHFInfo will use it directly for the
// hf_gated_access_granted property instead of making a redundant API request.
func (hfm *hfModel) populateFromHFInfo(ctx context.Context, provider *hfModelProvider, hfInfo *hfModelInfo, sourceId string, originalModelName string, gatedAccessGranted *bool) {
	// Set model name
	modelName := hfInfo.ID
	if modelName == "" {
		modelName = hfInfo.ModelID
	}
	if modelName == "" {
		modelName = originalModelName
	}
	hfm.Name = modelName

	// Set ExternalId
	if hfInfo.ID != "" {
		hfm.ExternalId = &hfInfo.ID
	}

	// Set SourceId
	if sourceId != "" {
		hfm.SourceId = &sourceId
	}

	// Convert timestamps
	if hfInfo.CreatedAt != "" {
		if createTime, err := parseHFTime(hfInfo.CreatedAt); err == nil {
			createTimeStr := strconv.FormatInt(createTime, 10)
			hfm.CreateTimeSinceEpoch = &createTimeStr
		}
	}
	if hfInfo.UpdatedAt != "" {
		if updateTime, err := parseHFTime(hfInfo.UpdatedAt); err == nil {
			updateTimeStr := strconv.FormatInt(updateTime, 10)
			hfm.LastUpdateTimeSinceEpoch = &updateTimeStr
		}
	}

	// Extract license from tags
	// Skip license tags in custom properties to avoid duplication
	var filteredTags []string
	if len(hfInfo.Tags) > 0 {
		filteredTags = make([]string, 0, len(hfInfo.Tags))
		for _, tag := range hfInfo.Tags {
			if license, ok := strings.CutPrefix(tag, "license:"); ok {
				// Extract license (only first one)
				if hfm.License == nil {
					if license != "" {
						license = basecatalog.TransformLicenseToHumanReadable(license)
						hfm.License = &license
					}
				}
			} else {
				filteredTags = append(filteredTags, tag)
			}
		}
	}

	// Extract README from sibling files first (preferred source)
	// Check for common README filenames
	readmeFilenames := []string{"README.md", "readme.md", "Readme.md", "README", "readme"}

	for _, sibling := range hfInfo.Siblings {
		for _, readmeFilename := range readmeFilenames {
			if sibling.RFileName == readmeFilename {
				if readmeContent, err := provider.fetchFileContent(ctx, modelName, readmeFilename); err == nil {
					hfm.Readme = &readmeContent
					break
				} else {
					glog.V(2).Infof("Failed to fetch README from sibling file %s for model %s: %v", readmeFilename, modelName, err)
				}
			}
		}
		if hfm.Readme != nil {
			break
		}
	}

	// Extract description from cardData if available
	if hfInfo.CardData != nil {
		cardMap := hfInfo.CardData
		if nested, ok := cardMap["data"].(map[string]any); ok && nested != nil {
			cardMap = nested
		}

		// Extract description from cardData if available
		if desc, ok := cardMap["description"].(string); ok && desc != "" {
			hfm.Description = &desc
		}

		// Extract language from cardData if available
		// Handles both slice of any (e.g. ["en", "de"]) and plain string (e.g. "en")
		if langData, ok := cardMap["language"].([]any); ok && len(langData) > 0 {
			languages := make([]string, 0, len(langData))
			for _, lang := range langData {
				if langStr, ok := lang.(string); ok && langStr != "" {
					languages = append(languages, langStr)
				}
			}
			if len(languages) > 0 {
				hfm.Language = languages
			}
		} else if langDataStr, ok := cardMap["language"].([]string); ok && len(langDataStr) > 0 {
			hfm.Language = langDataStr
		} else if langStr, ok := cardMap["language"].(string); ok && strings.TrimSpace(langStr) != "" {
			hfm.Language = []string{strings.TrimSpace(langStr)}
		}

		// Extract license link from cardData if available
		// Check common field names for license link/URL
		if hfm.LicenseLink == nil {
			licenseLinkFields := []string{"license_link", "licenseLink", "license_url", "licenseUrl", "license"}
			for _, field := range licenseLinkFields {
				if link, ok := cardMap[field].(string); ok && link != "" {
					if strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") {
						hfm.LicenseLink = &link
						break
					}
				}
			}
		}
	}

	// Set provider from author
	if hfInfo.Author != "" {
		hfm.Provider = &hfInfo.Author
	}

	// Set library name
	if hfInfo.LibraryName != "" {
		hfm.LibraryName = &hfInfo.LibraryName
	}

	// Set logo
	hfm.Logo = &catalogModelLogo

	// Convert tasks
	var tasks []string
	if hfInfo.Task != "" {
		tasks = append(tasks, hfInfo.Task)
	}
	if hfInfo.PipelineTag != "" && hfInfo.PipelineTag != hfInfo.Task {
		tasks = append(tasks, hfInfo.PipelineTag)
	}
	if len(tasks) > 0 {
		hfm.Tasks = tasks
	}

	// Classify model type based on tasks (heuristic-based classification)
	modelType := classifyModelTypeFromTasks(tasks)

	// Convert tags and other metadata to custom properties
	customProps := make(map[string]apimodels.MetadataValue)

	// Add model_type classification (always set, including "unknown")
	customProps["model_type"] = apimodels.MetadataValue{
		MetadataStringValue: &apimodels.MetadataStringValue{
			StringValue: string(modelType),
		},
	}

	customProps["hf_private"] = apimodels.MetadataValue{
		MetadataStringValue: &apimodels.MetadataStringValue{
			StringValue: strconv.FormatBool(hfInfo.Private),
		},
	}

	customProps["hf_gated"] = apimodels.MetadataValue{
		MetadataStringValue: &apimodels.MetadataStringValue{
			StringValue: hfInfo.Gated.String(),
		},
	}

	// Determine hf_access_type: public | private | gated_auto | gated_manual
	accessType := deriveHFAccessType(hfInfo)
	customProps["hf_access_type"] = apimodels.MetadataValue{
		MetadataStringValue: &apimodels.MetadataStringValue{
			StringValue: accessType,
		},
	}

	// For gated models, record whether the token holder has been granted
	// access. When the caller already resolved this (gatedAccessGranted !=
	// nil) we reuse that result to avoid a redundant API call and keep the
	// metadata consistent with the blocking decision. Otherwise fall back to
	// a fresh checkGatedAccess call (transient failures omit the property so
	// downstream consumers can distinguish "unknown" from "false").
	if strings.HasPrefix(accessType, "gated_") {
		if gatedAccessGranted != nil {
			customProps["hf_gated_access_granted"] = apimodels.MetadataValue{
				MetadataStringValue: &apimodels.MetadataStringValue{
					StringValue: strconv.FormatBool(*gatedAccessGranted),
				},
			}
		} else {
			granted, err := provider.checkGatedAccess(ctx, hfInfo.ID)
			if err != nil {
				glog.V(2).Infof("Gated access check failed for %s: %v (omitting hf_gated_access_granted)", hfInfo.ID, err)
			} else {
				customProps["hf_gated_access_granted"] = apimodels.MetadataValue{
					MetadataStringValue: &apimodels.MetadataStringValue{
						StringValue: strconv.FormatBool(granted),
					},
				}
			}
		}
	}

	if len(filteredTags) > 0 {
		if tagsJSON, err := json.Marshal(filteredTags); err == nil {
			customProps["hf_tags"] = apimodels.MetadataValue{
				MetadataStringValue: &apimodels.MetadataStringValue{
					StringValue: string(tagsJSON),
				},
			}
		}
	}

	if hfInfo.Config != nil {
		if len(hfInfo.Config.Architectures) > 0 {
			if archJSON, err := json.Marshal(hfInfo.Config.Architectures); err == nil {
				customProps["hf_architectures"] = apimodels.MetadataValue{
					MetadataStringValue: &apimodels.MetadataStringValue{
						StringValue: string(archJSON),
					},
				}
			}
		}
		if hfInfo.Config.ModelType != "" {
			customProps["hf_model_type"] = apimodels.MetadataValue{
				MetadataStringValue: &apimodels.MetadataStringValue{
					StringValue: hfInfo.Config.ModelType,
				},
			}
		}
	}

	// HuggingFace model page URL
	customProps["hf_url"] = apimodels.MetadataValue{
		MetadataStringValue: &apimodels.MetadataStringValue{
			StringValue: provider.baseURL + "/" + hfInfo.ID,
		},
	}

	if len(customProps) > 0 {
		hfm.SetCustomProperties(customProps)
	}
}

func (p *hfModelProvider) Models(ctx context.Context) (<-chan ModelProviderRecord, error) {
	// Read the catalog - may return partial results with an error if any models fail to be loaded
	catalog, fetchErr := p.getModelsFromHF(ctx)

	// If we got no models AND an error, return the error immediately
	if fetchErr != nil && len(catalog) == 0 {
		return nil, fetchErr
	}

	ch := make(chan ModelProviderRecord)
	go func() {
		defer close(ch)

		// Send the initial list right away, then send error status if there was a partial failure
		p.emitWithError(ctx, catalog, fetchErr, ch)

		// Set up periodic polling with configurable interval
		ticker := time.NewTicker(p.syncInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				glog.Infof("Periodic sync: reprocessing all models for source %s", p.sourceId)
				// Re-validate credentials so expired/revoked tokens are detected.
				p.refreshCredentialStatus(ctx)
				catalog, err := p.getModelsFromHF(ctx)
				// Even if there's an error, emit successful models first, then signal the error
				if len(catalog) > 0 || err == nil {
					p.emitWithError(ctx, catalog, err, ch)
				} else {
					// Total failure: no models fetched. Emit a per-model
					// error (populates failedModels so the loader's
					// completeFailure guard prevents orphan wipe) followed
					// by a bare completion record carrying fresh credential
					// status from refreshCredentialStatus.
					glog.Errorf("unable to reprocess Hugging Face models: %v", err)
					done := ctx.Done()
					select {
					case ch <- ModelProviderRecord{Error: errors.New(err.Error())}:
					case <-done:
						continue
					}
					select {
					case ch <- ModelProviderRecord{SourceStatusOpts: p.credOpts}:
					case <-done:
					}
				}
			}
		}
	}()

	return ch, nil
}

// expandModelNames takes a list of model identifiers (which may include wildcards)
// and returns a list of concrete model names by expanding any wildcard patterns.
// Uses the same logic as FetchModelsForPreview.
func (p *hfModelProvider) expandModelNames(ctx context.Context, modelIdentifiers []string) ([]string, error) {
	var allNames []string
	var failedPatterns []string
	var wildcardPatterns []string

	for _, pattern := range modelIdentifiers {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		patternType, org, searchPrefix := parseModelPattern(pattern)

		switch patternType {
		case PatternInvalid:
			return nil, fmt.Errorf("wildcard pattern %q is not supported - Hugging Face requires a specific organization (e.g., 'ibm-granite/*' or 'meta-llama/Llama-2-*')", pattern)

		case PatternOrgAll, PatternOrgPrefix:
			wildcardPatterns = append(wildcardPatterns, pattern)
			glog.Infof("Expanding wildcard pattern: %s (org=%s, prefix=%s)", pattern, org, searchPrefix)
			models, err := p.listModelsByAuthor(ctx, org, searchPrefix)
			if err != nil {
				failedPatterns = append(failedPatterns, pattern)
				glog.Warningf("Failed to expand wildcard pattern %s: %v", pattern, err)
				continue
			}
			allNames = append(allNames, models...)

		case PatternExact:
			// Direct model name - no expansion needed
			allNames = append(allNames, pattern)
		}
	}

	// Check error conditions for wildcard pattern failures
	if len(wildcardPatterns) > 0 && len(allNames) == 0 {
		// All wildcard patterns failed AND no results from exact patterns - this is an error
		if len(failedPatterns) > 0 {
			return nil, fmt.Errorf("no models found: %v", failedPatterns)
		} else {
			return nil, fmt.Errorf("no models found")
		}
	} else if len(failedPatterns) > 0 {
		// Some patterns failed but we have results - log warning and continue with partial results
		glog.Warningf("Some wildcard patterns failed to expand and were skipped: %v", failedPatterns)
	}

	return allNames, nil
}

func (p *hfModelProvider) getModelsFromHF(ctx context.Context) ([]ModelProviderRecord, error) {
	// First expand any wildcard patterns to concrete model names
	expandedModels, err := p.expandModelNames(ctx, p.includedModels)
	if err != nil {
		return nil, fmt.Errorf("failed to expand model patterns: %w", err)
	}

	var records []ModelProviderRecord
	currentTime := time.Now().UnixMilli()
	lastSyncedStr := strconv.FormatInt(currentTime, 10)

	var failedModels []string

	for _, modelName := range expandedModels {
		// Skip if excluded - check before fetching to avoid unnecessary API calls
		if !p.filter.Allows(modelName) {
			glog.V(2).Infof("Skipping excluded model: %s", modelName)
			continue
		}

		modelInfo, err := p.fetchModelInfo(ctx, modelName)
		if err != nil {
			glog.Errorf("Failed to fetch model info for %s: %v", modelName, err)
			failedModels = append(failedModels, modelName)
			continue
		}

		// Check if model is gated without access granted - block from loading.
		// Transient failures (429, 5xx, network errors) are treated as failed
		// models so existing catalog entries are preserved until the check succeeds.
		// gatedAccess is forwarded to convertHFModelToRecord so the
		// hf_gated_access_granted property uses the same result.
		shouldBlock, gatedAccess, gatedErr := p.shouldBlockGatedModel(ctx, modelInfo)
		if gatedErr != nil {
			glog.Errorf("Failed to check gated access for %s: %v", modelName, gatedErr)
			failedModels = append(failedModels, modelName)
			continue
		}
		if shouldBlock {
			accessType := deriveHFAccessType(modelInfo)
			if p.apiKey == "" {
				glog.Warningf("Blocking gated model %s (%s) from catalog: no API key configured. Set HF_API_KEY or HF_API_KEY_%s environment variable to enable access", modelName, accessType, envVarSuffix(p.sourceId))
			} else {
				glog.Warningf("Blocking gated model %s (%s) from catalog: access not granted. Please accept the license terms on https://huggingface.co/%s", modelName, accessType, modelName)
			}
			continue
		}

		record := p.convertHFModelToRecord(ctx, modelInfo, modelName, gatedAccess)

		// Additional safety check: verify the final model name is not excluded
		// (in case the model name changed during conversion, e.g., from hfInfo.ID)
		if record.Model.GetAttributes() != nil && record.Model.GetAttributes().Name != nil {
			finalModelName := *record.Model.GetAttributes().Name
			if !p.filter.Allows(finalModelName) {
				glog.V(2).Infof("Skipping excluded model (after conversion): %s", finalModelName)
				continue
			}
		}

		// Add last_synced property to the model
		if record.Model != nil {
			if modelImpl, ok := record.Model.(*catalogmodels.CatalogModelImpl); ok {
				customProps := modelImpl.CustomProperties
				if customProps == nil {
					customProps = &[]models.Properties{}
				}
				// Add last_synced property
				*customProps = append(*customProps, models.NewStringProperty("last_synced", lastSyncedStr, true))
				modelImpl.CustomProperties = customProps
			}
		}

		records = append(records, record)
	}

	if len(failedModels) > 0 {
		return records, &PartiallyAvailableError{FailedModels: failedModels}
	}

	return records, nil
}

func (p *hfModelProvider) fetchModelInfo(ctx context.Context, modelName string) (*hfModelInfo, error) {
	// The HF API requires the full model identifier: org/model-name (aka repo/model-name)

	// Normalize the model name (remove any leading/trailing slashes)
	modelName = strings.Trim(modelName, "/")

	// Construct the API URL with the full model identifier
	apiURL := fmt.Sprintf("%s/api/models/%s", p.baseURL, modelName)

	glog.V(2).Infof("Fetching Hugging Face model info from: %s", apiURL)

	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set User-Agent header (Hugging Face API expects this)
	req.Header.Set("User-Agent", "model-registry-catalog")

	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch model info for %s: %w", modelName, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Hugging Face API returned status %d for model %s: %s", resp.StatusCode, modelName, string(bodyBytes))
	}

	var modelInfo hfModelInfo
	if err := json.NewDecoder(resp.Body).Decode(&modelInfo); err != nil {
		return nil, fmt.Errorf("failed to decode model info for %s: %w", modelName, err)
	}

	// Ensure ID is set from modelName if not present in API response
	if modelInfo.ID == "" {
		modelInfo.ID = modelName
	}

	return &modelInfo, nil
}

// shouldBlockGatedModel determines if a gated model should be blocked from
// being loaded into the catalog. A gated model is blocked if:
// - The model is gated (either gated_auto or gated_manual)
// - AND the API key holder has not been granted access to it
//
// The returned gatedAccess pointer can be forwarded to populateFromHFInfo so
// the hf_gated_access_granted property is set from the same API result,
// avoiding a redundant request and a consistency window.
func (p *hfModelProvider) shouldBlockGatedModel(ctx context.Context, modelInfo *hfModelInfo) (bool, *bool, error) {
	if modelInfo == nil {
		return false, nil, nil
	}

	accessType := deriveHFAccessType(modelInfo)

	// Only block if model is gated
	if !strings.HasPrefix(accessType, "gated_") {
		glog.V(3).Infof("Model %s is not gated (access_type=%s), will not block", modelInfo.ID, accessType)
		return false, nil, nil
	}

	// Check if access has been granted
	hasAccess, err := p.checkGatedAccess(ctx, modelInfo.ID)
	if err != nil {
		return false, nil, fmt.Errorf("gated access check failed for %s: %w", modelInfo.ID, err)
	}

	glog.V(2).Infof("Model %s is gated (type=%s): hasAccess=%v, shouldBlock=%v", modelInfo.ID, accessType, hasAccess, !hasAccess)

	// Block if gated but no access
	return !hasAccess, &hasAccess, nil
}

// checkGatedAccess checks whether the configured API key has been granted
// access to a gated model by calling the HF auth-check endpoint.
//
// Returns (true, nil) when access is granted (HTTP 200), (false, nil) for
// definitive auth rejections (401/403) or when no API key is configured, and
// (false, error) for transient failures (429, 5xx, network errors) so callers
// can distinguish a genuine denial from an inconclusive check.
func (p *hfModelProvider) checkGatedAccess(ctx context.Context, modelName string) (bool, error) {
	if p.apiKey == "" {
		glog.V(2).Infof("No API key configured; cannot check gated access for %s", modelName)
		return false, nil
	}

	modelName = strings.Trim(modelName, "/")
	apiURL := fmt.Sprintf("%s/api/models/%s/auth-check", p.baseURL, modelName)

	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return false, fmt.Errorf("failed to create auth-check request for %s: %w", modelName, err)
	}

	req.Header.Set("User-Agent", "model-registry-catalog")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("failed to check gated access for %s: %w", modelName, err)
	}
	defer resp.Body.Close()
	// Drain the body so the connection can be reused.
	_, _ = io.ReadAll(resp.Body)

	switch {
	case resp.StatusCode == http.StatusOK:
		glog.V(2).Infof("Auth-check for %s returned status %d (access=true)", modelName, resp.StatusCode)
		return true, nil
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		glog.V(2).Infof("Auth-check for %s returned status %d (access=false)", modelName, resp.StatusCode)
		return false, nil
	default:
		return false, fmt.Errorf("auth-check for %s returned unexpected status %d", modelName, resp.StatusCode)
	}
}

// fetchFileContent fetches the content of a file from Hugging Face repository
func (p *hfModelProvider) fetchFileContent(ctx context.Context, modelName string, filename string) (string, error) {
	// Normalize the model name (remove any leading/trailing slashes)
	modelName = strings.Trim(modelName, "/")

	// Construct the API URL for raw file content
	// Hugging Face API endpoint: {baseURL}/{model_id}/raw/main/{filename}
	apiURL := fmt.Sprintf("%s/%s/raw/main/%s", p.baseURL, modelName, filename)

	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	// Set User-Agent header
	req.Header.Set("User-Agent", "model-registry-catalog")

	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch file %s for model %s: %w", filename, modelName, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("Hugging Face API returned status %d for file %s in model %s: %s", resp.StatusCode, filename, modelName, string(bodyBytes))
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read file content for %s in model %s: %w", filename, modelName, err)
	}

	return string(bodyBytes), nil
}

// convertHFModelToRecord builds a ModelProviderRecord from Hugging Face model
// info. gatedAccessGranted, when non-nil, is forwarded to populateFromHFInfo
// so the metadata property is set from the already-resolved access check
// rather than making a second API call.
func (p *hfModelProvider) convertHFModelToRecord(ctx context.Context, hfInfo *hfModelInfo, originalModelName string, gatedAccessGranted *bool) ModelProviderRecord {
	// Create hfModel and populate it from HF API data
	hfm := &hfModel{}
	hfm.populateFromHFInfo(ctx, p, hfInfo, p.sourceId, originalModelName, gatedAccessGranted)

	// Convert to database model
	model := catalogmodels.CatalogModelImpl{}

	// Convert model attributes
	modelName := hfm.Name
	attrs := &catalogmodels.CatalogModelAttributes{
		Name:       &modelName,
		ExternalID: hfm.ExternalId,
	}

	// Convert timestamps if available
	if hfm.CreateTimeSinceEpoch != nil {
		if createTime, err := strconv.ParseInt(*hfm.CreateTimeSinceEpoch, 10, 64); err == nil {
			attrs.CreateTimeSinceEpoch = &createTime
		}
	}
	if hfm.LastUpdateTimeSinceEpoch != nil {
		if updateTime, err := strconv.ParseInt(*hfm.LastUpdateTimeSinceEpoch, 10, 64); err == nil {
			attrs.LastUpdateTimeSinceEpoch = &updateTime
		}
	}

	model.Attributes = attrs

	// Convert model properties
	properties, customProperties := convertHFModelProperties(&hfm.CatalogModel)
	if len(properties) > 0 {
		model.Properties = &properties
	}
	if len(customProperties) > 0 {
		model.CustomProperties = &customProperties
	}

	// Create model artifact with hf:// protocol for KServe CSI deployment
	artifacts := []sharedmodels.CatalogArtifact{}
	if hfm.ExternalId != nil && *hfm.ExternalId != "" {
		// Construct hf:// URI using the Hugging Face model ID
		hfUri := fmt.Sprintf("hf://%s", *hfm.ExternalId)
		artifactType := "model-artifact"
		artifactName := fmt.Sprintf("%s-hf-artifact", modelName)

		// Create CatalogModelArtifact
		modelArtifact := &catalogmodels.CatalogModelArtifactImpl{}
		modelArtifact.Attributes = &catalogmodels.CatalogModelArtifactAttributes{
			Name:         &artifactName,
			URI:          &hfUri,
			ArtifactType: &artifactType,
			ExternalID:   hfm.ExternalId,
		}

		// Add timestamps if available from parent model
		if attrs.CreateTimeSinceEpoch != nil {
			modelArtifact.Attributes.CreateTimeSinceEpoch = attrs.CreateTimeSinceEpoch
		}
		if attrs.LastUpdateTimeSinceEpoch != nil {
			modelArtifact.Attributes.LastUpdateTimeSinceEpoch = attrs.LastUpdateTimeSinceEpoch
		}

		artifacts = append(artifacts, sharedmodels.CatalogArtifact{
			CatalogModelArtifact: modelArtifact,
		})
	}

	return ModelProviderRecord{
		Model:     &model,
		Artifacts: artifacts,
	}
}

// convertHFModelProperties converts CatalogModel properties to database format
func convertHFModelProperties(catalogModel *apimodels.CatalogModel) ([]models.Properties, []models.Properties) {
	var properties []models.Properties
	var customProperties []models.Properties

	// Regular properties
	if catalogModel.Description != nil {
		properties = append(properties, models.NewStringProperty("description", *catalogModel.Description, false))
	}
	if catalogModel.Readme != nil {
		properties = append(properties, models.NewStringProperty("readme", *catalogModel.Readme, false))
	}
	if catalogModel.Provider != nil {
		properties = append(properties, models.NewStringProperty("provider", *catalogModel.Provider, false))
	}
	if catalogModel.License != nil {
		humanReadableLicense := basecatalog.TransformLicenseToHumanReadable(*catalogModel.License)
		properties = append(properties, models.NewStringProperty("license", humanReadableLicense, false))
	}
	if catalogModel.LicenseLink != nil {
		properties = append(properties, models.NewStringProperty("license_link", *catalogModel.LicenseLink, false))
	}
	if catalogModel.LibraryName != nil {
		properties = append(properties, models.NewStringProperty("library_name", *catalogModel.LibraryName, false))
	}
	if catalogModel.Logo != nil {
		properties = append(properties, models.NewStringProperty("logo", *catalogModel.Logo, false))
	}
	if catalogModel.SourceId != nil {
		properties = append(properties, models.NewStringProperty("source_id", *catalogModel.SourceId, false))
	}

	// Convert array properties
	if len(catalogModel.Tasks) > 0 {
		if tasksJSON, err := json.Marshal(catalogModel.Tasks); err == nil {
			properties = append(properties, models.NewStringProperty("tasks", string(tasksJSON), false))
		}
	}
	if len(catalogModel.Language) > 0 {
		if languageJSON, err := json.Marshal(catalogModel.Language); err == nil {
			properties = append(properties, models.NewStringProperty("language", string(languageJSON), false))
		}
	}

	// Convert custom properties from the CatalogModel
	if catalogModel.CustomProperties != nil {
		for key, value := range catalogModel.GetCustomProperties() {
			prop := convertMetadataValueToProperty(key, value)
			customProperties = append(customProperties, prop)
		}
	}

	return properties, customProperties
}

// parseHFTime parses Hugging Face timestamp format (ISO 8601)
func parseHFTime(timeStr string) (int64, error) {
	t, err := time.Parse(time.RFC3339, timeStr)
	if err != nil {
		return 0, err
	}
	return t.UnixMilli(), nil
}

// deriveHFAccessType returns the access type classification for a Hugging Face model.
// Possible values: "public", "private", "gated_auto", "gated_manual".
func deriveHFAccessType(hfInfo *hfModelInfo) string {
	if hfInfo.Private {
		return "private"
	}
	switch hfInfo.Gated.String() {
	case "auto":
		return "gated_auto"
	case "manual":
		return "gated_manual"
	case "true":
		// Legacy boolean format from HF API; treated as automatic gating.
		return "gated_auto"
	default:
		return "public"
	}
}

func (p *hfModelProvider) emit(ctx context.Context, models []ModelProviderRecord, out chan<- ModelProviderRecord) {
	p.emitWithError(ctx, models, nil, out)
}

// emitWithError sends all successfully loadedmodels to the channel, then sends a final empty record.
// If err is non-nil, the final record will include the error to signal a partial failure
// (some models were loaded successfully, but others failed).
func (p *hfModelProvider) emitWithError(ctx context.Context, models []ModelProviderRecord, err error, out chan<- ModelProviderRecord) {
	done := ctx.Done()
	for _, model := range models {
		// Check if model should be excluded by name
		if model.Model.GetAttributes() != nil && model.Model.GetAttributes().Name != nil {
			modelName := *model.Model.GetAttributes().Name
			if !p.filter.Allows(modelName) {
				glog.V(2).Infof("Skipping excluded model in emit: %s", modelName)
				continue
			}
		}

		select {
		case out <- model:
		case <-done:
			return
		}
	}

	// Send an empty record to indicate that we're done with the batch.
	// Include any error to signal partial failure (models loaded, but some failed).
	// Include current credential status so the loader can persist fresh values.
	select {
	case out <- ModelProviderRecord{Error: err, SourceStatusOpts: p.credOpts}:
	case <-done:
	}
}

// errHFAuthFailed is a sentinel indicating the token was rejected (401/403).
// Other validateCredentials errors are transient and should not flip
// authenticated to false.
var errHFAuthFailed = errors.New("Hugging Face authentication failed")

// validateCredentials checks if the Hugging Face API key credentials are valid.
// On success it returns the HF username associated with the token.
// Auth rejections (401/403) are wrapped with errHFAuthFailed so callers can
// distinguish them from transient failures.
func (p *hfModelProvider) validateCredentials(ctx context.Context) (string, error) {
	glog.Infof("Validating Hugging Face API credentials")

	// Make a simple API call to validate credentials
	apiURL := p.baseURL + "/api/whoami-v2"
	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create validation request: %w", err)
	}

	req.Header.Set("User-Agent", "model-registry-catalog")

	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to validate Hugging Face credentials: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", fmt.Errorf("%w: HTTP %d", errHFAuthFailed, resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("Hugging Face API validation failed with status: %d: %s", resp.StatusCode, string(bodyBytes))
	}

	var whoami struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&whoami); err != nil {
		glog.Warningf("Hugging Face credentials validated but failed to parse whoami response: %v", err)
		return "", nil
	}

	glog.Infof("Hugging Face credentials validated successfully (user: %s)", whoami.Name)
	return whoami.Name, nil
}

// refreshCredentialStatus re-validates the stored API key via /api/whoami-v2
// and updates p.credOpts with the result. Called on each periodic sync tick
// so that expired or revoked tokens are detected without a pod restart.
// Transient errors (5xx, timeouts) leave the previous credential status
// unchanged so a momentary outage doesn't tell operators to rotate a good key.
func (p *hfModelProvider) refreshCredentialStatus(ctx context.Context) {
	if p.apiKey == "" {
		var authed *bool
		if p.hasOriginalKey {
			authed = new(false)
		}
		p.credOpts = []basecatalog.SourceStatusOption{
			basecatalog.WithCredentials(p.hasOriginalKey, authed, ""),
		}
		return
	}

	username, err := p.validateCredentials(ctx)
	if err != nil {
		if errors.Is(err, errHFAuthFailed) {
			glog.Warningf("Credential re-validation rejected for source %s: %v", p.sourceId, err)
			p.credOpts = []basecatalog.SourceStatusOption{
				basecatalog.WithCredentials(p.hasOriginalKey, new(false), ""),
			}
		} else {
			glog.Warningf("Credential re-validation transient error for source %s (keeping previous status): %v", p.sourceId, err)
		}
		return
	}

	p.credOpts = []basecatalog.SourceStatusOption{
		basecatalog.WithCredentials(p.hasOriginalKey, new(true), username),
	}
}

// sanitizeHFProperties validates security-sensitive properties and returns the env var name to
// use for the API key, or "" when no valid apiKeyEnvVar property is set. The apiKeyEnvVar property
// is accepted only when it equals defaultAPIKeyEnvVar ("HF_API_KEY") or starts with
// apiKeyEnvVarPrefix ("HF_API_KEY_"); all other values are rejected. Custom URLs are always
// rejected to prevent SSRF. In both cases the property is removed from the map to prevent it from
// leaking into downstream metadata.
func sanitizeHFProperties(props map[string]any, label string) string {
	var envVarName string
	if envVar, ok := props[apiKeyEnvVarKey].(string); ok && envVar != "" {
		if envVar == defaultAPIKeyEnvVar || strings.HasPrefix(envVar, apiKeyEnvVarPrefix) {
			envVarName = envVar
		} else {
			glog.Warningf("%s: apiKeyEnvVar %q rejected; must be %q or start with %q — falling back to default",
				label, envVar, defaultAPIKeyEnvVar, apiKeyEnvVarPrefix)
		}
		delete(props, apiKeyEnvVarKey)
	}
	if url, ok := props[urlKey].(string); ok && url != "" {
		glog.Warningf("%s: custom URL %q ignored (SSRF prevention)", label, url)
		delete(props, urlKey)
	}
	return envVarName
}

// envVarSuffixMaxLen bounds envVarSuffix's output to 63 characters — the same
// limit Kubernetes enforces on label values — so a source ID always yields a
// value usable both as an env var suffix here and as the
// "hub.kubeflow.org/hf-source" label value set by the BFF (see
// hfSourceLabelValue in
// clients/ui/bff/internal/repositories/model_catalog_settings.go). The two
// must stay in sync: whatever normalization changes here should be mirrored
// there, and vice versa.
const envVarSuffixMaxLen = 63

// envVarSuffix converts a source ID into a suffix usable in an environment
// variable name (and, via the same normalization in the BFF, as a Kubernetes
// label value): it uppercases the ID, replaces every character that is not
// A-Z, 0-9, or '_' with '_', trims leading/trailing '_', and truncates to
// envVarSuffixMaxLen characters (re-trimming any trailing '_' left by the
// truncation). For example "my-source" becomes "MY_SOURCE", and "_test"
// becomes "TEST".
func envVarSuffix(sourceID string) string {
	var b strings.Builder
	b.Grow(len(sourceID))
	for _, r := range strings.ToUpper(sourceID) {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	raw := b.String()

	trimmed := strings.Trim(raw, "_")
	if len(trimmed) > envVarSuffixMaxLen {
		trimmed = strings.TrimRight(trimmed[:envVarSuffixMaxLen], "_")
	}

	// Degenerate case: the ID normalized to all underscores (e.g. "___").
	// Fall back to the untrimmed form rather than returning "".
	if trimmed == "" {
		return raw
	}
	return trimmed
}

// resolveSavedHFAPIKey reads the environment variable assigned to a source with
// a saved credential reference. Such a source must not use another source's key
// through the global fallback.
func resolveSavedHFAPIKey(sourceID, propertyEnvVar string) (string, string) {
	envVarName := propertyEnvVar
	if envVarName == "" {
		envVarName = apiKeyEnvVarPrefix + envVarSuffix(sourceID)
	}
	return os.Getenv(envVarName), envVarName
}

// resolveHFAPIKey resolves the Hugging Face API key for a source without a
// saved credential reference. Precedence (first non-empty wins):
//  1. The env var named by a validly-set apiKeyEnvVar property (propertyEnvVar).
//  2. HF_API_KEY_<SOURCEID>, where <SOURCEID> is the source ID transformed by envVarSuffix.
//  3. HF_API_KEY, the global fallback.
//
// Returns "" when none are set, meaning requests are made unauthenticated.
func resolveHFAPIKey(sourceID, propertyEnvVar string) string {
	if propertyEnvVar != "" {
		if key := os.Getenv(propertyEnvVar); key != "" {
			return key
		}
	}
	if key := os.Getenv(apiKeyEnvVarPrefix + envVarSuffix(sourceID)); key != "" {
		return key
	}
	return os.Getenv(defaultAPIKeyEnvVar)
}

// parseSyncInterval reads the optional syncInterval property (a duration
// string such as "1s", "10s", "1m" or "24h") and returns the interval for
// periodic syncing. It falls back to defaultSyncInterval when the property is
// unset, cannot be parsed, or is not positive, since time.NewTicker panics on
// a non-positive interval. For testing, a shorter interval can be used to
// speed up tests.
func parseSyncInterval(props map[string]any) time.Duration {
	syncInterval, ok := props[syncIntervalKey].(string)
	if !ok || syncInterval == "" {
		return defaultSyncInterval
	}
	parsed, err := time.ParseDuration(syncInterval)
	if err != nil {
		glog.Warningf("Invalid syncInterval duration string %q, using default: %v", syncInterval, err)
		return defaultSyncInterval
	}
	if parsed <= 0 {
		glog.Warningf("syncInterval %q must be positive, using default: %v", syncInterval, defaultSyncInterval)
		return defaultSyncInterval
	}
	return parsed
}

func newHFModelProvider(ctx context.Context, source *basecatalog.ModelSource, reldir string) (<-chan ModelProviderRecord, error) {
	p := &hfModelProvider{}
	p.client = &http.Client{Timeout: 30 * time.Second}

	// Parse Source ID
	sourceId := source.GetId()
	if sourceId == "" {
		return nil, fmt.Errorf("missing source ID for Hugging Face catalog")
	}
	p.sourceId = sourceId

	// Reject custom URLs (SSRF prevention) and validate apiKeyEnvVar (must be HF_API_KEY or HF_API_KEY_*).
	apiKeyEnvVar := sanitizeHFProperties(source.Properties, "HuggingFace catalog")
	savedCredential, _ := source.Properties["apiKey"].(string)
	var apiKey string
	if savedCredential != "" {
		var expectedEnvVar string
		apiKey, expectedEnvVar = resolveSavedHFAPIKey(sourceId, apiKeyEnvVar)
		if apiKey == "" {
			setSourceCredentialStatus(source, false, nil, "")
			return nil, fmt.Errorf("saved Hugging Face credential for source %q is unavailable to the catalog service: %s is not set; check credential injection and restart the catalog rollout", sourceId, expectedEnvVar)
		}
	} else {
		// Sources without a saved credential retain optional authentication and
		// may use a source-specific or global environment variable.
		apiKey = resolveHFAPIKey(sourceId, apiKeyEnvVar)
	}
	if apiKey == "" {
		glog.Infof("No API key configured for Hugging Face. Only public models and limited data for gated models will be available.")
	}
	p.apiKey = apiKey
	p.baseURL = defaultHuggingFaceURL

	allowedOrg, _ := source.Properties[allowedOrgKey].(string)
	restrictToOrg(allowedOrg, &source.IncludedModels, &source.ExcludedModels)

	p.syncInterval = parseSyncInterval(source.Properties)

	// Record whether a key was originally resolved, before prefix validation
	// may clear p.apiKey. Used by refreshCredentialStatus so hasApiKey stays
	// consistent across sync ticks.
	p.hasOriginalKey = apiKey != ""

	var hfUsername string
	var authSuccess bool // true only when validateCredentials returned nil error
	if p.apiKey != "" {
		hasValidPrefix := strings.HasPrefix(p.apiKey, "hf_")
		if !hasValidPrefix {
			if savedCredential != "" {
				setSourceCredentialStatus(source, true, new(false), "")
				return nil, fmt.Errorf("saved Hugging Face credential for source %q is invalid: API key must start with 'hf_'", sourceId)
			}
			// API key is set but doesn't have expected prefix, warn and continue without authentication
			glog.Infof("API key does not have expected 'hf_' prefix. Only public models and limited data for gated models will be available.")
			p.apiKey = "" // Clear invalid key to prevent its use
		}
		if hasValidPrefix {
			// Validate credentials only if API key has correct format
			username, err := p.validateCredentials(ctx)
			if err != nil {
				glog.Errorf("Hugging Face catalog credential validation failed: %v", err)
				// Record credential status on source before returning error
				setSourceCredentialStatus(source, true, new(false), "")
				return nil, fmt.Errorf("failed to validate Hugging Face catalog credentials: %w", err)
			}
			authSuccess = true
			hfUsername = username
		}
	}

	// Record credential status on the source for downstream status reporting.
	var authed *bool
	if p.hasOriginalKey {
		// A token was provided: true if validation succeeded, false if
		// malformed or failed. Derives from the error path, not from
		// username, because validateCredentials returns ("", nil) when
		// whoami is 200 but the body won't decode.
		authed = new(authSuccess)
	}
	setSourceCredentialStatus(source, p.hasOriginalKey, authed, hfUsername)
	p.credOpts = []basecatalog.SourceStatusOption{basecatalog.WithCredentials(p.hasOriginalKey, authed, hfUsername)}

	// Use top-level IncludedModels from Source as the list of models to fetch
	// These can be specific model names (required for HF API) or patterns
	if len(source.IncludedModels) == 0 {
		return nil, fmt.Errorf("includedModels cannot be empty for Hugging Face catalog")
	}

	p.includedModels = source.IncludedModels

	// Create ModelFilter from source configuration (handles IncludedModels/ExcludedModels from Source)
	// Note: IncludedModels are used both for fetching and filtering
	filter, err := NewModelFilterFromSource(source, nil, nil)
	if err != nil {
		return nil, err
	}
	p.filter = filter

	return p.Models(ctx)
}

func init() {
	if err := RegisterModelProvider("hf", newHFModelProvider); err != nil {
		panic(err)
	}
}

// NewHFPreviewProvider creates an hfModelProvider for preview use.
// It initializes the provider from a PreviewConfig without starting the full model loading.
// The API key is read directly from the config properties (supplied by the caller)
// rather than from server-side environment variables, so that preview works with
// the user's token before it is saved as a Kubernetes Secret.
func NewHFPreviewProvider(config *PreviewConfig) (*hfModelProvider, error) {
	p := &hfModelProvider{
		client:       &http.Client{Timeout: 30 * time.Second},
		baseURL:      defaultHuggingFaceURL,
		maxModels:    defaultMaxModels,
		syncInterval: defaultSyncInterval,
		sourceId:     "preview", // Mark this as preview mode for logging
	}

	// Reject custom URLs to prevent SSRF; the base URL is always the
	// official HuggingFace API regardless of what the caller sends.
	if customURL, exists := config.Properties[urlKey]; exists {
		glog.Warningf("HuggingFace preview: custom URL %q was ignored for security reasons (SSRF prevention)", customURL)
		delete(config.Properties, urlKey)
	}

	// Use the API key supplied directly in the request properties.
	// Do NOT fall back to server-side env vars — preview should only
	// authenticate with the caller-provided key.
	if apiKey, ok := config.Properties["apiKey"].(string); ok && apiKey != "" {
		if !strings.HasPrefix(apiKey, "hf_") {
			return nil, fmt.Errorf("invalid Hugging Face API key: must start with 'hf_' prefix")
		}
		p.apiKey = apiKey
		delete(config.Properties, "apiKey")
	} else {
		glog.Infof("No API key provided for Hugging Face preview. Only public models and limited data for gated models will be available.")
	}

	allowedOrg, _ := config.Properties[allowedOrgKey].(string)
	restrictToOrg(allowedOrg, &config.IncludedModels, &config.ExcludedModels)

	if len(config.IncludedModels) == 0 {
		return nil, fmt.Errorf("includedModels is required for HuggingFace source preview (specifies which models to fetch from HuggingFace)")
	}

	// Parse maxModels limit (optional, defaults to 500)
	// This limit is applied PER PATTERN (e.g., each "org/*" pattern gets its own limit)
	// to prevent overloading the Hugging Face API and respect rate limiting.
	// Set to 0 to disable the limit.
	if maxModels, ok := config.Properties[maxModelsKey]; ok {
		switch v := maxModels.(type) {
		case int:
			p.maxModels = v
		case int64:
			p.maxModels = int(v)
		case float64:
			p.maxModels = int(v)
		}
	}

	return p, nil
}

// hfListModel represents a single model in the Hugging Face list API response.
type hfListModel struct {
	ID        string      `json:"id"`
	ModelID   string      `json:"modelId,omitempty"`
	Author    string      `json:"author,omitempty"`
	Private   bool        `json:"private,omitempty"`
	Gated     gatedString `json:"gated,omitempty"`
	Downloads int         `json:"downloads,omitempty"`
}

// hfPreviewModelResult holds enriched model info for preview responses.
type hfPreviewModelResult struct {
	Name               string
	AccessType         string // "public", "private", "gated_auto", "gated_manual"
	GatedAccessGranted *bool  // nil when unknown (e.g. wildcard-listed models)
}

// PatternType indicates how to handle an includedModels pattern.
type PatternType int

const (
	PatternExact     PatternType = iota // e.g., "org/model-name" - direct fetch
	PatternOrgAll                       // e.g., "org/*" - list all from org
	PatternOrgPrefix                    // e.g., "org/prefix*" - list from org with search
	PatternInvalid                      // e.g., "*", "*/*" - not supported
)

// parseModelPattern analyzes a model identifier to determine how to fetch it.
// Returns: patternType, org, searchPrefix
func parseModelPattern(pattern string) (PatternType, string, string) {
	pattern = strings.TrimSpace(pattern)

	// Reject unsupported wildcard patterns that would try to list all Hugging Face models
	// Hugging Face has millions of models, so we require a specific organization
	if pattern == "*" || pattern == "*/*" {
		return PatternInvalid, "", ""
	}

	// Reject patterns like "*/something" where org is a wildcard
	if strings.HasPrefix(pattern, "*/") {
		return PatternInvalid, "", ""
	}

	// Check if it's an org/* pattern
	if org, ok := strings.CutSuffix(pattern, "/*"); ok {
		// Ensure org is not empty or just whitespace
		if org == "" || strings.TrimSpace(org) == "" {
			return PatternInvalid, "", ""
		}
		return PatternOrgAll, org, ""
	}

	parts := strings.SplitN(pattern, "/", 2)

	org := parts[0]
	// Ensure org is not empty or a wildcard
	if org == "" || strings.Contains(org, "*") {
		return PatternInvalid, "", ""
	}

	var model string
	if len(parts) == 2 {
		model = parts[1]
		if model == "" {
			return PatternInvalid, "", ""
		}
	}

	// Check if it has a wildcard after org/prefix
	if prefix, ok := strings.CutSuffix(model, "*"); ok {
		if prefix != "" {
			return PatternOrgPrefix, org, prefix
		}
	}

	// Exact model name
	return PatternExact, "", ""
}

// listModelsByAuthor fetches all models from an organization using the Hugging Face list API with pagination.
// If searchPrefix is provided, it filters models that start with that prefix.
func (p *hfModelProvider) listModelsByAuthor(ctx context.Context, author string, searchPrefix string) ([]string, error) {
	var allModels []string
	limit := 100 // Max allowed by HF API
	cursor := ""

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		// Check if we've reached the maxModels limit for this pattern
		// (maxModels is applied per-pattern to respect HF API rate limits)
		if p.maxModels > 0 && len(allModels) >= p.maxModels {
			glog.Warningf("Reached maxModels limit (%d) for pattern author=%s, stopping pagination", p.maxModels, author)
			break
		}

		// Build API URL
		apiURL := fmt.Sprintf("%s/api/models?author=%s&limit=%d", p.baseURL, author, limit)
		if searchPrefix != "" {
			apiURL += "&search=" + searchPrefix
		}
		if cursor != "" {
			apiURL += "&cursor=" + cursor
		}

		glog.V(2).Infof("Fetching Hugging Face models list: %s", apiURL)

		req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create list request: %w", err)
		}

		req.Header.Set("User-Agent", "model-registry-catalog")
		if p.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+p.apiKey)
		}

		resp, err := p.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("failed to list models for author %s: %w", author, err)
		}

		if resp.StatusCode != http.StatusOK {
			bodyBytes, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			return nil, fmt.Errorf("Hugging Face API returned status %d for author %s: %s", resp.StatusCode, author, string(bodyBytes))
		}

		var models []hfListModel
		if err := json.NewDecoder(resp.Body).Decode(&models); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("failed to decode models list for author %s: %w", author, err)
		}
		resp.Body.Close()

		// Extract model IDs
		for _, m := range models {
			// Check limit before adding each model
			if p.maxModels > 0 && len(allModels) >= p.maxModels {
				break
			}

			modelID := m.ID
			if modelID == "" {
				modelID = m.ModelID
			}
			if modelID == "" {
				continue
			}

			// If we have a search prefix, double-check it matches
			// (HF search is fuzzy, so we need to verify)
			if searchPrefix != "" {
				// Extract the model name part (after org/)
				parts := strings.SplitN(modelID, "/", 2)
				if len(parts) == 2 {
					modelName := parts[1]
					if !strings.HasPrefix(strings.ToLower(modelName), strings.ToLower(searchPrefix)) {
						continue
					}
				}
			}

			allModels = append(allModels, modelID)
		}

		// Check for next page via Link header
		linkHeader := resp.Header.Get("Link")
		nextCursor := parseNextCursor(linkHeader)
		if nextCursor == "" || len(models) < limit {
			// No more pages
			break
		}
		cursor = nextCursor
	}

	glog.Infof("Listed %d models from author %s (maxModels: %d)", len(allModels), author, p.maxModels)
	return allModels, nil
}

// listModelDetailsByAuthor is like listModelsByAuthor but requests expanded
// fields (gated, private) and returns full hfListModel structs so callers can
// derive access-type metadata without additional per-model API calls.
func (p *hfModelProvider) listModelDetailsByAuthor(ctx context.Context, author string, searchPrefix string) ([]hfListModel, error) {
	var allModels []hfListModel
	limit := 100
	cursor := ""

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		if p.maxModels > 0 && len(allModels) >= p.maxModels {
			glog.Warningf("Reached maxModels limit (%d) for pattern author=%s, stopping pagination", p.maxModels, author)
			break
		}

		apiURL := fmt.Sprintf("%s/api/models?author=%s&limit=%d&expand[]=gated", p.baseURL, author, limit)
		if searchPrefix != "" {
			apiURL += "&search=" + searchPrefix
		}
		if cursor != "" {
			apiURL += "&cursor=" + cursor
		}

		glog.V(2).Infof("Fetching Hugging Face models list (details): %s", apiURL)

		req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create list request: %w", err)
		}

		req.Header.Set("User-Agent", "model-registry-catalog")
		if p.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+p.apiKey)
		}

		resp, err := p.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("failed to list models for author %s: %w", author, err)
		}

		if resp.StatusCode != http.StatusOK {
			bodyBytes, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			return nil, fmt.Errorf("Hugging Face API returned status %d for author %s: %s", resp.StatusCode, author, string(bodyBytes))
		}

		var models []hfListModel
		if err := json.NewDecoder(resp.Body).Decode(&models); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("failed to decode models list for author %s: %w", author, err)
		}
		resp.Body.Close()

		for _, m := range models {
			if p.maxModels > 0 && len(allModels) >= p.maxModels {
				break
			}

			if m.ID == "" {
				m.ID = m.ModelID
			}
			if m.ID == "" {
				continue
			}

			if searchPrefix != "" {
				parts := strings.SplitN(m.ID, "/", 2)
				if len(parts) == 2 {
					modelName := parts[1]
					if !strings.HasPrefix(strings.ToLower(modelName), strings.ToLower(searchPrefix)) {
						continue
					}
				}
			}

			allModels = append(allModels, m)
		}

		linkHeader := resp.Header.Get("Link")
		nextCursor := parseNextCursor(linkHeader)
		if nextCursor == "" || len(models) < limit {
			break
		}
		cursor = nextCursor
	}

	glog.Infof("Listed %d models (details) from author %s (maxModels: %d)", len(allModels), author, p.maxModels)
	return allModels, nil
}

// deriveListModelAccessType derives the access type from an hfListModel.
func deriveListModelAccessType(m *hfListModel) string {
	if m.Private {
		return "private"
	}
	switch m.Gated.String() {
	case "auto":
		return "gated_auto"
	case "manual":
		return "gated_manual"
	case "true":
		return "gated_auto"
	default:
		return "public"
	}
}

// parseNextCursor extracts the cursor for the next page from the Link header.
// Link header format: <url>; rel="next"
func parseNextCursor(linkHeader string) string {
	if linkHeader == "" {
		return ""
	}

	// Parse Link header for rel="next"
	for link := range strings.SplitSeq(linkHeader, ",") {
		link = strings.TrimSpace(link)
		if strings.Contains(link, `rel="next"`) {
			// Extract URL between < and >
			start := strings.Index(link, "<")
			end := strings.Index(link, ">")
			if start >= 0 && end > start {
				nextURL := link[start+1 : end]
				// Extract cursor parameter from URL
				if _, cursor, ok := strings.Cut(nextURL, "cursor="); ok {
					// Handle if there are more parameters after cursor
					if ampIdx := strings.Index(cursor, "&"); ampIdx >= 0 {
						cursor = cursor[:ampIdx]
					}
					return cursor
				}
			}
		}
	}
	return ""
}

// FetchModelsForPreview fetches model info from Hugging Face API for the given
// model identifiers and returns enriched preview results including access type.
// Supports patterns like "org/*" and "org/prefix*" which use the paginated list API.
func (p *hfModelProvider) FetchModelsForPreview(ctx context.Context, modelIdentifiers []string) ([]hfPreviewModelResult, error) {
	if len(modelIdentifiers) == 0 {
		return nil, fmt.Errorf("includedModels is required for Hugging Face source preview")
	}

	// Pre-flight whoami check: verify the token before doing any work.
	// An invalid token is an immediate error; no API key means we skip
	// gated-access lookups later.
	authenticated := false
	if p.apiKey != "" {
		if _, err := p.validateCredentials(ctx); err != nil {
			return nil, fmt.Errorf("failed to validate HuggingFace credentials: %w", err)
		}
		authenticated = true
	}

	var results []hfPreviewModelResult

	for _, pattern := range modelIdentifiers {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		patternType, org, searchPrefix := parseModelPattern(pattern)

		switch patternType {
		case PatternInvalid:
			return nil, fmt.Errorf("wildcard pattern %q is not supported - Hugging Face requires a specific organization (e.g., 'ibm-granite/*' or 'meta-llama/Llama-2-*')", pattern)

		case PatternOrgAll, PatternOrgPrefix:
			// Use paginated list API with expanded gated field
			glog.Infof("Using Hugging Face list API for pattern: %s (org=%s, prefix=%s)", pattern, org, searchPrefix)
			models, err := p.listModelDetailsByAuthor(ctx, org, searchPrefix)
			if err != nil {
				glog.Warningf("Failed to list models for pattern %s: %v", pattern, err)
				continue
			}
			for i := range models {
				r := hfPreviewModelResult{
					Name:       models[i].ID,
					AccessType: deriveListModelAccessType(&models[i]),
				}
				// For gated models, check whether the token holder has been
				// granted access via the HF auth-check endpoint.
				// Transient errors are logged; GatedAccessGranted stays nil (unknown).
				if authenticated && strings.HasPrefix(r.AccessType, "gated_") {
					granted, err := p.checkGatedAccess(ctx, r.Name)
					if err != nil {
						glog.Warningf("Gated access check failed for preview model %s: %v", r.Name, err)
					} else {
						r.GatedAccessGranted = &granted
					}
				}
				results = append(results, r)
			}

		case PatternExact:
			// Direct fetch for exact model name — full info available
			modelInfo, err := p.fetchModelInfo(ctx, pattern)
			if err != nil {
				glog.Warningf("Failed to fetch model info for preview: %s: %v", pattern, err)
				results = append(results, hfPreviewModelResult{Name: pattern})
				continue
			}

			actualName := modelInfo.ID
			if actualName == "" {
				actualName = pattern
			}

			r := hfPreviewModelResult{
				Name:       actualName,
				AccessType: deriveHFAccessType(modelInfo),
			}

			// For gated models, check whether the token holder has been
			// granted access via the HF auth-check endpoint.
			// Transient errors are logged; GatedAccessGranted stays nil (unknown).
			if authenticated && strings.HasPrefix(r.AccessType, "gated_") {
				granted, err := p.checkGatedAccess(ctx, actualName)
				if err != nil {
					glog.Warningf("Gated access check failed for preview model %s: %v", actualName, err)
				} else {
					r.GatedAccessGranted = &granted
				}
			}

			results = append(results, r)
		}
	}

	return results, nil
}

// restrictToOrg prefixes included and excluded model lists with an
// organization name for convenience and to prevent any other organization from
// being retrieved.
//
// The prefixed lists are always freshly allocated. Callers pass slices taken
// from a copied ModelSource, and a struct copy shares its slices' backing
// arrays with the original, so writing in place would leak the prefix into the
// shared source collection (and re-prefix it on every leader transition).
func restrictToOrg(org string, included *[]string, excluded *[]string) {
	if org == "" {
		// No op
		return
	}

	prefix := org + "/"

	if included != nil {
		if len(*included) == 0 {
			*included = []string{prefix + "*"}
		} else {
			*included = prefixPatterns(prefix, *included)
		}
	}

	if excluded != nil && len(*excluded) > 0 {
		*excluded = prefixPatterns(prefix, *excluded)
	}
}

// prefixPatterns returns a new slice with prefix prepended to every pattern,
// leaving the input slice untouched.
func prefixPatterns(prefix string, patterns []string) []string {
	out := make([]string, len(patterns))
	for i, p := range patterns {
		out[i] = prefix + p
	}
	return out
}

// setSourceCredentialStatus records hasApiKey, authenticated, and hfUsername on the source's
// CatalogSource so that the loader can persist them for the GET /sources response.
func setSourceCredentialStatus(source *basecatalog.ModelSource, hasApiKey bool, authenticated *bool, hfUsername string) {
	source.SetHasApiKey(hasApiKey)
	if authenticated == nil {
		source.SetAuthenticatedNil()
	} else {
		source.SetAuthenticated(*authenticated)
	}
	if hfUsername != "" {
		source.SetHfUsername(hfUsername)
	} else {
		source.SetHfUsernameNil()
	}
}
