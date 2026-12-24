package agent

import (
	"context"

	"github.com/go-chi/chi/v5"

	mapset "github.com/deckarep/golang-set/v2"

	"github.com/kubeflow/hub/catalog/internal/catalog/agentcatalog"
	agentmodels "github.com/kubeflow/hub/catalog/internal/catalog/agentcatalog/models"
	agentservice "github.com/kubeflow/hub/catalog/internal/catalog/agentcatalog/service"
	"github.com/kubeflow/hub/catalog/internal/catalog/basecatalog"
	"github.com/kubeflow/hub/catalog/internal/db/models"
	"github.com/kubeflow/hub/catalog/internal/plugin"
	v1 "github.com/kubeflow/hub/catalog/internal/server/openapi/v1"
	v1alpha1 "github.com/kubeflow/hub/catalog/internal/server/openapi/v1alpha1"
	"github.com/kubeflow/hub/internal/platform/datastore"
)

var _ plugin.Reconnectable = (*Plugin)(nil)

type Plugin struct {
	*plugin.PluginBase
	loader   *agentcatalog.AgentLoader
	services agentcatalog.Services
}

func (p *Plugin) Name() string                   { return "agent" }
func (p *Plugin) Version() string                { return "v1alpha1" }
func (p *Plugin) Description() string            { return "Agent catalog" }
func (p *Plugin) BasePath() string               { return "/api/agent_catalog/v1alpha1" }
func (p *Plugin) Migrations() []plugin.Migration { return nil }

func (p *Plugin) DatastoreEntries() []plugin.DatastoreEntry {
	return []plugin.DatastoreEntry{
		{
			TypeName: agentservice.AgentTypeName,
			Category: "context",
			Spec: datastore.NewSpecType(agentservice.NewAgentRepository).
				AddString("source_id").
				AddString("displayName").
				AddString("description").
				AddString("readme").
				AddString("framework").
				AddStruct("labels").
				AddString("logo").
				AddString("repositoryUrl").
				AddStruct("env").
				AddStruct("artifacts"),
		},
		{
			TypeName: agentservice.AgentTemplateArtifactTypeName,
			Category: "artifact",
			Spec: datastore.NewSpecType(agentservice.NewAgentTemplateArtifactRepository).
				AddString("content"),
		},
	}
}

func buildAgentServices(repoSet datastore.RepoSet) agentcatalog.Services {
	return agentcatalog.Services{
		AgentRepository:                 plugin.GetRepo[agentmodels.AgentRepository](repoSet),
		AgentTemplateArtifactRepository: plugin.GetRepo[agentmodels.AgentTemplateArtifactRepository](repoSet),
		CatalogSourceRepository:         plugin.GetRepo[models.CatalogSourceRepository](repoSet),
		PropertyOptionsRepository:       plugin.GetRepo[models.PropertyOptionsRepository](repoSet),
	}
}

func (p *Plugin) Init(_ context.Context, cfg plugin.Config) error {
	p.services = buildAgentServices(cfg.RepoSet)

	base := basecatalog.NewBaseLoader(cfg.ConfigPaths)
	p.loader = agentcatalog.NewAgentLoader(p.services, base)

	p.PluginBase = plugin.NewPluginBase(plugin.PluginBaseConfig{
		Name:        "agent",
		State:       base,
		Loader:      p.loader,
		FileWatcher: basecatalog.GetMonitor(),
		SourceIDs: func() mapset.Set[string] {
			ids := mapset.NewSet[string]()
			for id := range p.loader.Sources.AllSources() {
				ids.Add(id)
			}
			return ids
		},
	})

	return nil
}

func (p *Plugin) Reconnect(_ context.Context, cfg plugin.Config) error {
	p.services = buildAgentServices(cfg.RepoSet)
	p.loader.UpdateServices(p.services)
	return nil
}

func (p *Plugin) AgentSources() *agentcatalog.AgentSourceCollection {
	return p.loader.Sources
}

func (p *Plugin) RegisterRoutes(router chi.Router) error {
	provider := agentcatalog.NewDBAgentCatalog(p.services, p.loader.Sources)

	// v1alpha1 routes
	alphaSvc := v1alpha1.NewAgentCatalogServiceAPIService(provider, p.loader.Sources)
	alphaCtrl := v1alpha1.NewAgentCatalogServiceAPIController(alphaSvc)
	for _, route := range alphaCtrl.OrderedRoutes() {
		router.Method(route.Method, route.Pattern, route.HandlerFunc)
	}

	// v1 routes
	v1Svc := v1.NewAgentCatalogServiceAPIService(provider, p.loader.Sources)
	v1Ctrl := v1.NewAgentCatalogServiceAPIController(v1Svc)
	for _, route := range v1Ctrl.OrderedRoutes() {
		router.Method(route.Method, route.Pattern, route.HandlerFunc)
	}

	return nil
}
