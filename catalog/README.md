# Model Catalog Service

The Model Catalog Service provides a **read-only discovery service** for ML models across multiple catalog sources. It acts as a federated metadata aggregation layer, allowing users to search and discover models from various external catalogs through a unified REST API.

## Architecture Overview

The catalog service operates as a **metadata aggregation layer** that:
- Federates model discovery across different external catalogs
- Provides a unified REST API for model search and discovery
- Uses pluggable source providers for extensibility
- Operates without traditional database storage (file-based configuration)

### Supported Catalog Sources

- **YAML Catalog** - Static YAML files containing model metadata
- **Hugging Face Hub** - Discover models from Hugging Face's model repository

## REST API

### Base URL
`/api/model_catalog/v1alpha1`

### Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/sources` | List all catalog sources with pagination |
| `GET` | `/models` | Search models across sources (requires `source` parameter) |
| `GET` | `/sources/{source_id}/models/{model_name+}` | Get specific model details |
| `GET` | `/sources/{source_id}/models/{model_name}/artifacts` | List model artifacts |

### OpenAPI Specification

View the complete API specification:
- [Swagger UI](https://www.kubeflow.org/docs/components/model-registry/reference/model-catalog-rest-api/#swagger-ui)
- [Swagger Playground](https://petstore.swagger.io/?url=https://raw.githubusercontent.com/kubeflow/hub/main/api/openapi/catalog.yaml)

## Data Models

### CatalogSource
Simple source metadata:
```json
{
  "id": "string",
  "name": "string"
}
```

### CatalogModel
Rich model metadata including:
- Basic info: `name`, `description`, `readme`, `maturity`
- Technical: `language[]`, `tasks[]`, `libraryName`
- Legal: `license`, `licenseLink`, `provider`
- Extensible: `customProperties` (key-value metadata)

### CatalogModelArtifact
Artifact references:
```json
{
  "uri": "string",
  "customProperties": {}
}
```

## Custom Properties

Custom properties provide extensible metadata for models and artifacts beyond the predefined schema fields. They enable storing domain-specific metadata, classification tags, and arbitrary key-value data.

### Overview

Custom properties can be attached to:
- **CatalogModel**: Model-level metadata (e.g., model type, validation status)
- **CatalogModelArtifact**: Artifact-level metadata (e.g., validation date, deployment targets)
- **CatalogMetricsArtifact**: Metrics metadata (e.g., benchmark names, hardware configurations)

Each custom property consists of:
- **Key**: Property name (string)
- **Value**: Typed metadata value with one of the following types:
  - `MetadataStringValue`: String values
  - `MetadataIntValue`: Integer values
  - `MetadataDoubleValue`: Floating-point values
  - `MetadataBoolValue`: Boolean values

### Model Type Property

The `model_type` custom property is a standardized property for categorizing models by their AI/ML paradigm. It enables filtering and governance based on model characteristics.

#### Specification

**Property Name**: `model_type`

**Metadata Type**: `MetadataStringValue`

**Allowed Values**:
- `predictive` - Traditional ML models (regression, classification, forecasting, clustering, etc.)
- `generative` - Generative AI models (LLMs, diffusion models, GANs, VAEs, etc.)
- `unknown` - Model type not yet determined or not applicable

#### Usage

The `model_type` property should be set as a custom property on model artifacts to indicate the model's category:

**YAML Format** (for YAML catalog sources):
```yaml
models:
  - name: my-regression-model
    description: Sales forecasting model
    customProperties:
      model_type:
        metadataType: MetadataStringValue
        string_value: "predictive"
    artifacts:
      - uri: oci://registry.example.com/models/sales-forecast:v1.0

  - name: my-llm-model
    description: Large language model for text generation
    customProperties:
      model_type:
        metadataType: MetadataStringValue
        string_value: "generative"
    artifacts:
      - uri: oci://registry.example.com/models/text-generator:v2.0
```

**REST API Response** (JSON):
```json
{
  "name": "my-regression-model",
  "description": "Sales forecasting model",
  "customProperties": {
    "model_type": {
      "metadataType": "MetadataStringValue",
      "string_value": "predictive"
    }
  }
}
```

#### Model Type Classification Guide

**Predictive Models** (`predictive`):
- Regression models (linear, polynomial, etc.)
- Classification models (logistic regression, SVM, random forest, etc.)
- Time-series forecasting
- Clustering algorithms
- Anomaly detection
- Traditional neural networks (CNNs for classification, RNNs for prediction)
- Gradient boosting models (XGBoost, LightGBM, CatBoost)
- Recommendation systems (collaborative filtering)

**Generative Models** (`generative`):
- Large Language Models (LLMs) - GPT, BERT, Llama, etc.
- Text-to-image models - Stable Diffusion, DALL-E, etc.
- Generative Adversarial Networks (GANs)
- Variational Autoencoders (VAEs)
- Diffusion models
- Text-to-speech and speech-to-text models
- Code generation models
- Transformer-based generation models

**Unknown** (`unknown`):
- Hybrid models that combine both paradigms
- Experimental models under development
- Models where classification is not yet determined

#### Automatic Classification for Hugging Face Models

The Hugging Face catalog provider automatically classifies models based on their task types. When a model is imported from Hugging Face, the `model_type` custom property is set based on the model's declared tasks using a heuristic classification system.

**Classification Heuristic:**

The classification logic examines the model's task list and:
1. Checks if any task matches the **generative tasks** set → classifies as `"generative"`
2. Checks if any task matches the **predictive tasks** set → classifies as `"predictive"`
3. If both generative and predictive tasks are present, **generative takes priority**
4. If no matching tasks are found → classifies as `"unknown"`

**Task Mappings:**

The following Hugging Face task types are mapped to model types:

**Generative Tasks** (maps to `"generative"`):
- `text-generation` - Text generation models
- `summarization` - Text summarization models
- `translation` - Translation models
- `image-text-to-text`, `audio-text-to-text`, `video-text-to-text` - Multimodal language models
- `any-to-any` - Models with several input and output modalities
- `image-to-text` - Image captioning and OCR models
- `automatic-speech-recognition` - Speech-to-text models
- `text-to-image` - Text-to-image generation models
- `unconditional-image-generation` - Image generation models
- `image-to-image`, `image-text-to-image` - Image-to-image transformation models
- `text-to-video`, `image-to-video`, `image-text-to-video`, `video-to-video` - Video generation models
- `text-to-3d`, `image-to-3d` - 3D generation models
- `text-to-speech` - Text-to-speech synthesis models
- `text-to-audio` - Audio generation models
- `audio-to-audio` - Audio transformation models

**Predictive Tasks** (maps to `"predictive"`):
- `text-classification` - Text classification models
- `token-classification` - Token classification models, such as named entity recognition
- `image-classification` - Image classification models
- `video-classification` - Video classification models
- `zero-shot-classification`, `zero-shot-image-classification` - Zero-shot classification models
- `audio-classification` - Audio classification models
- `voice-activity-detection` - Voice activity detection models
- `question-answering`, `table-question-answering` - Question answering models
- `document-question-answering`, `visual-question-answering` - Document and visual QA models
- `object-detection`, `zero-shot-object-detection` - Object detection models
- `image-segmentation`, `mask-generation` - Image segmentation models
- `depth-estimation` - Depth estimation models
- `keypoint-detection` - Keypoint detection models
- `feature-extraction` - Feature extraction models
- `image-feature-extraction` - Image feature extraction models
- `sentence-similarity`, `text-ranking`, `visual-document-retrieval` - Embedding and reranking models
- `fill-mask` - Masked language models
- `tabular-classification`, `tabular-regression` - Models for tabular data
- `time-series-forecasting` - Time-series forecasting models

**Note:** The classification is performed automatically when models are fetched from Hugging Face. Models that don't match any known tasks will be classified as `"unknown"` and can be manually updated via the YAML catalog or API if needed.

### Hugging Face Access Properties

The Hugging Face catalog provider sets `hf_access_type` on every HF-sourced model. Presence of this property is the signal that the model came from Hugging Face; it is absent on non-HF models. UI consumers should switch on it for lock-icon and error messaging.

#### `hf_access_type`

**Metadata Type**: `MetadataStringValue`

**Values**: `public` | `private` | `gated_auto` | `gated_manual`

| Value | Meaning | Catalog behavior |
|-------|---------|------------------|
| `public` | Public Hugging Face repository | Full metadata; always loaded into catalog |
| `private` | Private repository | Only listed when the source has a valid token with org access; always has full metadata; loaded if accessible |
| `gated_auto` | Gated with automatic approval after the user accepts the license | See `hf_gated_access_granted` below |
| `gated_manual` | Gated with manual review by the model author | See `hf_gated_access_granted` below |

Legacy Hugging Face `gated: true` is treated as `gated_auto`. Private takes precedence over gated.

#### `hf_gated_access_granted`

**Metadata Type**: `MetadataStringValue`

**Values**: `"true"` | `"false"`

Present **only on gated models**. Controls whether the model is loaded into the catalog:

- **`"true"`**: The token holder has been granted access to the gated content. The model is **loaded into the catalog** with full metadata available (readme, description, tasks, etc.).
- **`"false"`**: The token holder has NOT been granted access to the gated content (lock / "request access" state). The model is **blocked from loading into the catalog** and will not appear in search results. A warning is logged when blocked. This prevents failed deployments due to inaccessible models.

**Important:** Gated models without access are still visible in **preview responses** (e.g., when configuring a catalog source), allowing operators to see which models are available but require access grants. To gain access, visit the model's page on Hugging Face and accept the license/access requirements.

#### `hf_url`

**Metadata Type**: `MetadataStringValue`

Direct hyperlink to the model's page on Hugging Face (e.g., `https://huggingface.co/meta-llama/Llama-3-8B`). Present on every HF-sourced model. UI consumers can use this to link users to the original model page on Hugging Face.

**Example: gated model, access granted (fully loaded into catalog)**
```json
{
  "name": "meta-llama/Llama-3-8B",
  "readme": "# Llama 3\n\nMeta's latest generation...",
  "description": "Llama 3 is Meta's latest large language model...",
  "customProperties": {
    "hf_access_type": { "string_value": "gated_auto", "metadataType": "MetadataStringValue" },
    "hf_gated_access_granted": { "string_value": "true", "metadataType": "MetadataStringValue" },
    "hf_url": { "string_value": "https://huggingface.co/meta-llama/Llama-3-8B", "metadataType": "MetadataStringValue" }
  }
}
```

**Example: gated model, access not granted (blocked from catalog; visible in preview only)**
```json
{
  "name": "meta-llama/Llama-3-8B",
  "description": "",
  "readme": "",
  "license": "unknown",
  "tasks": [],
  "customProperties": {
    "hf_access_type": { "string_value": "gated_auto", "metadataType": "MetadataStringValue" },
    "hf_gated_access_granted": { "string_value": "false", "metadataType": "MetadataStringValue" },
    "hf_url": { "string_value": "https://huggingface.co/meta-llama/Llama-3-8B", "metadataType": "MetadataStringValue" }
  }
}
```

**Note:** This model will NOT appear in catalog search results. To include it, visit the Hugging Face page and request access from the model author.

**Source token state** on `GET /sources` (token value is never returned):

| `hasApiKey` | `authenticated` | Meaning |
|-------------|-----------------|--------|
| `false` | `null` | No token stored |
| `true` | `true` | Token stored and validated |
| `true` | `false` | Token stored but validation failed (expired/revoked) |

Filter Hugging Face models by access type:
```bash
GET /api/model_catalog/v1alpha1/models?source=huggingface&filterQuery=hf_access_type.string_value='gated_auto'
```

### Querying and Filtering by Custom Properties

#### Filter by Model Type

Search for all generative AI models:
```bash
GET /api/model_catalog/v1alpha1/models?source=my-catalog&filterQuery=model_type.string_value='generative'
```

Search for predictive models:
```bash
GET /api/model_catalog/v1alpha1/models?source=my-catalog&filterQuery=model_type.string_value='predictive'
```

#### Combining Filters

Filter by model type and other criteria:
```bash
# Generative models with production maturity
GET /api/model_catalog/v1alpha1/models?source=my-catalog&filterQuery=model_type.string_value='generative' AND maturity='Production'

# Predictive models for specific tasks
GET /api/model_catalog/v1alpha1/models?source=my-catalog&filterQuery=model_type.string_value='predictive' AND tasks CONTAINS 'regression'
```

### Additional Custom Properties Examples

#### Validation and Certification

```yaml
customProperties:
  validated:
    metadataType: MetadataStringValue
    string_value: ""
  validation_status:
    metadataType: MetadataStringValue
    string_value: "certified"
  validation_date:
    metadataType: MetadataStringValue
    string_value: "2025-01-20"
  compliance:
    metadataType: MetadataStringValue
    string_value: "GDPR,CCPA,SOC2"
```

#### Performance and Hardware

```yaml
customProperties:
  hardware_type:
    metadataType: MetadataStringValue
    string_value: "H100"
  hardware_count:
    metadataType: MetadataIntValue
    int_value: "2"
  throughput_tps:
    metadataType: MetadataDoubleValue
    double_value: 1105.4
  latency_p95_ms:
    metadataType: MetadataDoubleValue
    double_value: 108.3
  min_vram_gb:
    metadataType: MetadataDoubleValue
    double_value: 265.0
  modelcar_image_size:
    metadataType: MetadataDoubleValue
    double_value: 405.19
```

##### VRAM and Container Image Size Metrics

The catalog supports specialized performance metrics for model deployment planning:

**Model-Level Metrics** (stored as custom properties on the model):

- **Minimum VRAM** (`min_vram_gb`): The minimum GPU memory required to run the model, in gigabytes.
- **Container Image Size**: Model container image size in GB (`modelcar_image_size`).

#### Deployment Metadata

```yaml
customProperties:
  deployment_type:
    metadataType: MetadataStringValue
    string_value: "production"
  framework_type:
    metadataType: MetadataStringValue
    string_value: "vllm"
  framework_version:
    metadataType: MetadataStringValue
    string_value: "v0.8.4"
  use_case:
    metadataType: MetadataStringValue
    string_value: "chatbot"
```

### Best Practices

1. **Use Standardized Properties**: For common use cases like `model_type`, use the documented property names and values to ensure consistency across catalogs.

2. **Choose Appropriate Types**: Select the correct metadata type for your values:
   - Use `MetadataStringValue` for text, enums, and identifiers
   - Use `MetadataIntValue` for counts and whole numbers
   - Use `MetadataDoubleValue` for measurements and metrics
   - Use `MetadataBoolValue` for flags

3. **Document Custom Properties**: Maintain documentation for any custom properties specific to your organization or use case.

4. **Validate Values**: When using enum-like properties (like `model_type`), validate values against the allowed set to prevent inconsistencies.

5. **Use Hierarchical Keys**: For complex metadata, consider using dot-notation or underscores to create logical groupings (e.g., `validation_status`, `hardware_type`).

## Configuration

The catalog service uses **file-based configuration** instead of traditional databases:

```yaml
# catalog-sources.yaml
catalogs:
  - id: "yaml-catalog"
    name: "Local YAML Catalog"
    type: "yaml"
    properties:
      path: "./models"
```

### Hugging Face Source Configuration

The Hugging Face catalog source allows you to discover and import models from the Hugging Face Hub. To configure a Hugging Face source:

#### 1. Set Your API Key

Setting a Hugging Face API key is optional. Hugging Face  requires an API key for authentication for full access to data of models that are private and/or gated. If an API key is NOT set, private models will be entirely unavailable and gated models will have limited metadata. By default, the service reads the API key from the `HF_API_KEY` environment variable:

**Getting a Hugging Face API Key:**
1. Sign up or log in to [Hugging Face](https://huggingface.co)
2. Go to your [Settings > Access Tokens](https://huggingface.co/settings/tokens)
3. Create a new token with "Read" permissions
4. Copy the token and set it as an environment variable

**For Kubernetes deployments:**
- Store the API key in a Kubernetes Secret
- Reference it in your deployment configuration
- The catalog service will read it from the configured environment variable (defaults to `HF_API_KEY`)

```bash
kubectl create secret generic model-catalog-hf-api-key \
  --from-literal=HF_API_KEY="your-api-key-here" \
  --dry-run=client -o yaml | kubectl apply -f -

kubectl rollout restart deployment model-catalog-server -n kubeflow
```

**Per-source API keys:**
Set `apiKeyEnvVar` to use a different API key per source. The value must be `HF_API_KEY` (the default) or start with `HF_API_KEY_` — for example, `HF_API_KEY_META` for a Meta-specific key. Other env var names are rejected. This lets operators supply separate credentials for different HuggingFace organizations without exposing arbitrary environment variables.

**Important Notes:**
- **Private Models**: Private models only appear when the source has a valid token with organization access, and they have all available metadata from Hugging Face (`hf_access_type="private"`). Without access the catalog omits the model entirely.
- **Gated Models**: Gated models are **blocked from being loaded into the catalog** when the token holder has not been granted access (`hf_gated_access_granted="false"`). This prevents deployment failures from models you cannot access. However, gated models are still visible in **preview responses** (when configuring sources), allowing operators to see what's available. Once you accept the model's terms on Hugging Face to request access from the organization, it will have `hf_gated_access_granted="true"` and will be loaded with full metadata. A warning is logged in the service logs when gated models are blocked.

#### 2. Configure the Source

Add a Hugging Face source to your `catalog-sources.yaml`:

```yaml
catalogs:
  - name: "Hugging Face Hub"
    id: "huggingface"
    type: "hf"
    enabled: true
    # Required: List of model identifiers to include
    # Format: "organization/model-name" or "username/model-name"
    # Supports wildcard patterns: "organization/*" or "organization/prefix*"
    includedModels:
      - "meta-llama/Llama-3.1-8B-Instruct"
      - "microsoft/phi-2"
      - "microsoft/phi-3*"  # All models starting with "phi-3"

    # Optional: Exclude specific models or patterns
    # Supports exact matches or patterns ending with "*"
    excludedModels:
      - "some-org/unwanted-model"
      - "another-org/test-*"  # Excludes all models starting with "test-"

    # Optional: Use a per-source API key (must be HF_API_KEY or start with HF_API_KEY_)
    properties:
      apiKeyEnvVar: "HF_API_KEY_MYORG"
```

#### Organization-Restricted Sources

You can restrict a source to only fetch models from a specific organization using the `allowedOrganization` property. This automatically prefixes all model patterns with the organization name:

```yaml
catalogs:
  - name: "Meta LLaMA Models"
    id: "meta-llama-models"
    type: "hf"
    enabled: true
    properties:
      allowedOrganization: "meta-llama"
      apiKeyEnvVar: "HF_API_KEY"
    includedModels:
      # These patterns are automatically prefixed with "meta-llama/"
      - "*"           # Expands to: meta-llama/*
      - "Llama-3*"    # Expands to: meta-llama/Llama-3*
      - "CodeLlama-*" # Expands to: meta-llama/CodeLlama-*
    excludedModels:
      - "*-4bit"      # Excludes: meta-llama/*-4bit
      - "*-GGUF"      # Excludes: meta-llama/*-GGUF
```

**Benefits of organization-restricted sources:**
- **Simplified configuration**: No need to repeat organization name in every pattern
- **Security**: Prevents accidental inclusion of models from other organizations
- **Convenience**: Use `"*"` to get all models from an organization
- **Performance**: Optimized API calls when fetching from a single organization

#### Model Filtering

Both `includedModels` and `excludedModels` are top-level properties (not nested under `properties`):

- **`includedModels`** (required): List of model identifiers to fetch from Hugging Face
- **`excludedModels`** (optional): List of models or patterns to exclude from the results

#### Supported Pattern Types

**Exact Model Names:**
```yaml
includedModels:
  - "meta-llama/Llama-3.1-8B-Instruct"  # Specific model
  - "microsoft/phi-2"                    # Specific model
```

**Wildcard Patterns:**

In `includedModels`, wildcards can match model names by a prefix.

```yaml
includedModels:
  - "microsoft/phi-*"      # All models starting with "phi-"
  - "meta-llama/Llama-3*"  # All models starting with "Llama-3"
  - "huggingface/*"        # All models from huggingface organization
```

**Organization-Only Patterns (with `allowedOrganization`):**
```yaml
properties:
  allowedOrganization: "meta-llama"
includedModels:
  - "*"          # All models from meta-llama organization
  - "Llama-3*"   # All meta-llama models starting with "Llama-3"
  - "CodeLlama-*" # All meta-llama models starting with "CodeLlama-"
```

#### Pattern Validation

**Valid patterns:**
- `"org/model"` - Exact model name
- `"org/prefix*"` - Models starting with prefix
- `"org/*"` - All models from organization
- `"*"` - All models (only when using `allowedOrganization`)

**Invalid patterns (will be rejected):**
- `"*"` - Global wildcard (without `allowedOrganization`)
- `"*/*"` - Global organization wildcard
- `"org*"` - Wildcard in organization name
- `"org/"` - Empty model name
- `"*prefix*"` - Multiple wildcards

#### Exclusion Patterns

The `excludedModels` property supports prefixes like `includedModels` and also suffixes and mid-name wildcards:
- **Exact matches**: `"meta-llama/Llama-3.1-8B-Instruct"` - excludes this specific model
- **Pattern matching**:
    - `"*-draft"` - excludes all models ending with "-draft"
    - `"Llama-3.*-Instruct"` - excludes all Llama 3.x models ending with "-Instruct"
- **Organization patterns**: `"test-org/*"` - excludes all models from test-org

## Development

### Prerequisites
- Go >= 1.26
- Java >= 11.0 (for OpenAPI generation)
- Node.js >= 20.0.0 (for GraphQL schema downloads)

### Building

Generate OpenAPI server code:
```bash
make gen/openapi-server
```

Generate OpenAPI client code:
```bash
make gen/openapi
```

### Project Structure

```
catalog/
├── cmd/                    # Main application entry point
├── internal/
│   ├── catalog/           # Core catalog logic and providers
│   │   ├── genqlient/     # GraphQL client generation
│   │   └── testdata/      # Test fixtures
│   └── server/openapi/    # REST API implementation
├── pkg/openapi/           # Generated OpenAPI client
├── scripts/               # Build and generation scripts
└── Makefile              # Build targets
```

### Adding New Catalog Providers

1. Implement the `CatalogSourceProvider` interface:
```go
type CatalogSourceProvider interface {
    GetModel(ctx context.Context, name string) (*model.CatalogModel, error)
    ListModels(ctx context.Context, params ListModelsParams) (model.CatalogModelList, error)
    GetArtifacts(ctx context.Context, name string) (*model.CatalogModelArtifactList, error)
}
```

2. Register your provider:
```go
catalog.RegisterCatalogType("my-catalog", func(source *Source) (CatalogSourceProvider, error) {
    return NewMyCatalogProvider(source)
})
```

### Testing

The catalog service includes comprehensive testing:
- Unit tests for core catalog logic
- Integration tests for provider implementations
- OpenAPI contract validation

### Configuration Hot Reloading

The service automatically reloads configuration when the catalog sources file changes, enabling dynamic catalog updates without service restarts.

## Integration

The catalog service is designed to complement the main Model Registry service by providing:
- External model discovery capabilities
- Unified metadata aggregation
- Read-only access to distributed model catalogs

For complete Kubeflow Hub documentation, see the [main README](../README.md).
