package skill

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	mapset "github.com/deckarep/golang-set/v2"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubeflow/hub/catalog/internal/catalog/basecatalog"
	skillmodels "github.com/kubeflow/hub/catalog/internal/catalog/skillcatalog/models"
	"github.com/kubeflow/hub/catalog/internal/db/models"
	"github.com/kubeflow/hub/catalog/internal/plugin"
	"github.com/kubeflow/hub/internal/platform/datastore"
)

type stubSkillRepo struct {
	skillmodels.SkillRepository
	typeID int32
}

func (r *stubSkillRepo) GetTypeID() int32 { return r.typeID }

type stubCatalogSourceRepo struct {
	models.CatalogSourceRepository
}

type stubPropertyOptionsRepo struct {
	models.PropertyOptionsRepository
}

func (r *stubPropertyOptionsRepo) List(_ models.PropertyOptionType, typeID int32) ([]models.PropertyOption, error) {
	return []models.PropertyOption{
		{
			TypeID:           typeID,
			Name:             "category",
			IsCustomProperty: true,
			StringValue:      []string{fmt.Sprintf("type-%d", typeID)},
		},
	}, nil
}

type stubRepoSet struct {
	repos map[reflect.Type]any
}

func (s *stubRepoSet) TypeMap() map[string]int32 { return nil }

func (s *stubRepoSet) Repository(t reflect.Type) (any, error) {
	repo, ok := s.repos[t]
	if !ok {
		return nil, fmt.Errorf("missing repository for %v", t)
	}
	return repo, nil
}

func newSkillRepoSet(typeID int32) datastore.RepoSet {
	return &stubRepoSet{
		repos: map[reflect.Type]any{
			reflect.TypeFor[skillmodels.SkillRepository]():      &stubSkillRepo{typeID: typeID},
			reflect.TypeFor[models.CatalogSourceRepository]():   &stubCatalogSourceRepo{},
			reflect.TypeFor[models.PropertyOptionsRepository](): &stubPropertyOptionsRepo{},
		},
	}
}

type failingFileWatcher struct {
	err error
}

func (w failingFileWatcher) Path(_ context.Context, _ string) (<-chan struct{}, error) {
	return nil, w.err
}

func TestSkillPlugin_ReconnectUpdatesServicesAndRoutes(t *testing.T) {
	p := &Plugin{}
	oldRepoSet := newSkillRepoSet(1)
	newRepoSet := newSkillRepoSet(99)

	require.NoError(t, p.Init(context.Background(), plugin.Config{RepoSet: oldRepoSet}))

	r1 := chi.NewRouter()
	require.NoError(t, p.RegisterRoutes(r1))

	rec1 := httptest.NewRecorder()
	r1.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/skill_catalog/v1/skills/filter_options", nil))
	require.Equal(t, http.StatusOK, rec1.Code)
	assert.Contains(t, rec1.Body.String(), `"type-1"`)

	require.NoError(t, p.Reconnect(context.Background(), plugin.Config{RepoSet: newRepoSet}))
	assert.Equal(t, int32(99), p.services.SkillRepository.GetTypeID())

	r2 := chi.NewRouter()
	require.NoError(t, p.RegisterRoutes(r2))

	rec2 := httptest.NewRecorder()
	r2.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/skill_catalog/v1/skills/filter_options", nil))
	require.Equal(t, http.StatusOK, rec2.Code)
	assert.Contains(t, rec2.Body.String(), `"type-99"`)
	assert.NotContains(t, rec2.Body.String(), `"type-1"`)
}

func TestSkillPlugin_HealthyReflectsPluginBase(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "sources.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte("skill_catalogs: []\n"), 0o600))

	p := &Plugin{}
	require.NoError(t, p.Init(context.Background(), plugin.Config{
		RepoSet:     newSkillRepoSet(1),
		ConfigPaths: []string{configPath},
	}))
	assert.True(t, p.Healthy(), "plugin should start healthy")

	base := basecatalog.NewBaseLoader([]string{configPath})
	p.PluginBase = plugin.NewPluginBase(plugin.PluginBaseConfig{
		Name:        "skill",
		State:       base,
		Loader:      p.loader,
		FileWatcher: failingFileWatcher{err: fmt.Errorf("watch failed")},
		SourceIDs:   func() mapset.Set[string] { return mapset.NewSet[string]() },
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, p.Start(ctx))
	defer func() { _ = p.Stop(context.Background()) }()

	assert.Eventually(t, func() bool {
		return !p.Healthy()
	}, time.Second, 5*time.Millisecond, "skill plugin Healthy() must reflect PluginBase health when watcher fails")
}
