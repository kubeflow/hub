package skillcatalog

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kubeflow/hub/catalog/internal/catalog/basecatalog"
	skillmodels "github.com/kubeflow/hub/catalog/internal/catalog/skillcatalog/models"
	sharedmodels "github.com/kubeflow/hub/catalog/internal/db/models"
)

type failOnceSkillRepo struct {
	*fakeSkillRepo
	failName   string
	failDelete bool
}

func (r *failOnceSkillRepo) Save(s skillmodels.Skill) (skillmodels.Skill, error) {
	if *s.GetAttributes().Name == r.failName {
		r.failName = ""
		return nil, fmt.Errorf("temporary save failure")
	}
	return r.fakeSkillRepo.Save(s)
}

func (r *failOnceSkillRepo) DeleteByID(id int32) error {
	if r.failDelete {
		r.failDelete = false
		return fmt.Errorf("temporary deletion failure")
	}
	return r.fakeSkillRepo.DeleteByID(id)
}

type retryResolver struct {
	calls  int
	commit string
	paths  []string
}

func (r *retryResolver) Resolve(context.Context, SkillRepository, string, *Credentials) ([]ResolvedSkill, error) {
	r.calls++
	var skills []ResolvedSkill
	for _, path := range r.paths {
		s := resolvedAt(path)
		s.ResolvedCommit = r.commit
		skills = append(skills, s)
	}
	return skills, nil
}

func (r *retryResolver) RemoteCommit(context.Context, SkillRepository, string, *Credentials) (string, error) {
	return r.commit, nil
}

func TestSyncSourceLocked_RetriesPartialSaveFailure(t *testing.T) {
	for _, restart := range []bool{false, true} {
		for _, failPath := range []string{"skills/a", "skills/b", "skills/c"} {
			t.Run(fmt.Sprintf("restart=%t/fail=%s", restart, failPath), func(t *testing.T) {
				repo := newFakeSkillRepo()
				missing := skillEntityName("src", "https://example.com/a.git", failPath, "v1")
				res := &retryResolver{commit: "abc", paths: []string{"skills/a", "skills/b", "skills/c"}}
				l := newReconcileLoader(repo, res)
				l.services.SkillRepository = &failOnceSkillRepo{fakeSkillRepo: repo, failName: missing}
				l.syncSourceLocked(context.Background(), "src", specWithOneRepo())
				require.Len(t, repo.names(), 2)
				if restart {
					l = newReconcileLoader(repo, res)
				}
				l.syncSourceLocked(context.Background(), "src", specWithOneRepo())
				require.Contains(t, repo.names(), missing, "transient failure must recover on the next sync")
				require.Equal(t, 2, res.calls)
				l.syncSourceLocked(context.Background(), "src", specWithOneRepo())
				require.Equal(t, 2, res.calls, "a completely saved ref becomes cacheable again")
			})
		}
	}
}

func TestSyncSourceLocked_RetriesPartialUpdate(t *testing.T) {
	for _, change := range []string{"config", "commit"} {
		for _, failPath := range []string{"skills/a", "skills/b"} {
			t.Run(change+"/"+failPath, func(t *testing.T) {
				repo := newFakeSkillRepo()
				res := &retryResolver{commit: "abc", paths: []string{"skills/a", "skills/b"}}
				l := newReconcileLoader(repo, res)
				spec := specWithOneRepo()
				l.syncSourceLocked(context.Background(), "src", spec)
				if change == "config" {
					spec.Repositories[0].Category = "new"
				} else {
					res.commit = "def"
				}
				l.services.SkillRepository = &failOnceSkillRepo{fakeSkillRepo: repo,
					failName: skillEntityName("src", "https://example.com/a.git", failPath, "v1")}
				l.syncSourceLocked(context.Background(), "src", spec)
				// Recreate the loader to ensure recovery does not rely on memory-only state.
				l = newReconcileLoader(repo, res)
				l.syncSourceLocked(context.Background(), "src", spec)
				require.Equal(t, 3, res.calls)
				for _, s := range repo.byName {
					require.Equal(t, res.commit, skillProperty(s, propResolvedCommit))
					require.Equal(t, spec.Repositories[0].Category, skillProperty(s, propCategory))
				}
				l.syncSourceLocked(context.Background(), "src", spec)
				require.Equal(t, 3, res.calls)
			})
		}
	}
}

func TestSyncSourceLocked_RetriesOrphanDeletion(t *testing.T) {
	repo := newFakeSkillRepo()
	res := &retryResolver{commit: "abc", paths: []string{"skills/a", "skills/b"}}
	l := newReconcileLoader(repo, res)
	spec := specWithOneRepo()
	l.syncSourceLocked(context.Background(), "src", spec)
	spec.Repositories[0].IncludedSkills = []string{"a"}
	res.paths = []string{"skills/a"}
	l.services.SkillRepository = &failOnceSkillRepo{fakeSkillRepo: repo, failDelete: true}
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Len(t, repo.names(), 2)
	l = newReconcileLoader(repo, res)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Len(t, repo.names(), 1)
	require.Equal(t, 3, res.calls)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 3, res.calls)
}

func TestSyncSourceLocked_ReindexesLegacyRowsOnce(t *testing.T) {
	repo := newFakeSkillRepo()
	res := &retryResolver{commit: "abc", paths: []string{"skills/a", "skills/b"}}
	l := newReconcileLoader(repo, res)
	spec := specWithOneRepo()
	l.syncSourceLocked(context.Background(), "src", spec)
	for _, s := range repo.byName {
		props := *s.GetProperties()
		filtered := props[:0]
		for _, p := range props {
			if p.Name != propRefSkillCount {
				filtered = append(filtered, p)
			}
		}
		*s.GetProperties() = filtered
	}
	l = newReconcileLoader(repo, res)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 2, res.calls)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 2, res.calls)
}

func TestIndexExistingByRef_RequiresCompleteConsistentRows(t *testing.T) {
	repository := specWithOneRepo().Repositories[0]
	cases := map[string]func([]skillmodels.Skill){
		"complete": func([]skillmodels.Skill) {},
		"missing count": func(rows []skillmodels.Skill) {
			props := rows[0].GetProperties()
			for i := range *props {
				if (*props)[i].Name == propRefSkillCount {
					(*props)[i].IntValue = nil
				}
			}
		},
		"mismatched count": func(rows []skillmodels.Skill) {
			props := rows[0].GetProperties()
			for i := range *props {
				if (*props)[i].Name == propRefSkillCount {
					(*props)[i].IntValue = i32Ptr(3)
				}
			}
		},
		"custom count is not internal": func(rows []skillmodels.Skill) {
			props := rows[0].GetProperties()
			for i := range *props {
				if (*props)[i].Name == propRefSkillCount {
					(*props)[i].IsCustomProperty = true
				}
			}
		},
		"mismatched commit": func(rows []skillmodels.Skill) {
			props := rows[0].GetProperties()
			for i := range *props {
				if (*props)[i].Name == propResolvedCommit {
					(*props)[i].StringValue = new("old")
				}
			}
		},
		"mismatched config": func(rows []skillmodels.Skill) {
			props := rows[0].GetProperties()
			for i := range *props {
				if (*props)[i].Name == propConfigDigest {
					(*props)[i].StringValue = new("old")
				}
			}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			rows := []skillmodels.Skill{
				buildSkillEntity(resolvedAt("skills/a"), repository, "src", 2),
				buildSkillEntity(resolvedAt("skills/b"), repository, "src", 2),
			}
			mutate(rows)
			for range 2 {
				known, _ := indexExistingByRef(rows)
				if name == "complete" {
					require.Equal(t, "abc", known(repository, "v1"))
				} else {
					require.Empty(t, known(repository, "v1"))
				}
				rows[0], rows[1] = rows[1], rows[0]
			}
		})
	}
}

type failingResolver struct{ calls int }

func (r *failingResolver) Resolve(context.Context, SkillRepository, string, *Credentials) ([]ResolvedSkill, error) {
	r.calls++
	return nil, fmt.Errorf("permanent resolve failure")
}

func (r *failingResolver) RemoteCommit(context.Context, SkillRepository, string, *Credentials) (string, error) {
	return "", fmt.Errorf("permanent resolve failure")
}

func TestSyncSourceLocked_BacksOffRepeatedFailures(t *testing.T) {
	repo := newFakeSkillRepo()
	res := &failingResolver{}
	now := time.Now()
	l := newReconcileLoader(repo, res)
	l.nowFunc = func() time.Time { return now }

	spec := specWithOneRepo()
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 1, res.calls, "the first attempt runs immediately")
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 2, res.calls, "the first failure never delays the next sync")
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 2, res.calls, "the second consecutive failure starts the backoff")

	now = now.Add(refRetryBaseDelay - time.Second)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 2, res.calls, "still inside the backoff window")

	now = now.Add(2 * time.Second)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 3, res.calls, "the attempt runs once the backoff expires")
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 3, res.calls, "the next failure doubles the delay")

	now = now.Add(2*refRetryBaseDelay + time.Second)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 4, res.calls, "the attempt runs after the doubled delay")
}

func TestSyncSourceLocked_BackoffKeepsStoredSkills(t *testing.T) {
	repo := newFakeSkillRepo()
	good := &retryResolver{commit: "abc", paths: []string{"skills/a", "skills/b"}}
	now := time.Now()
	l := newReconcileLoader(repo, good)
	l.nowFunc = func() time.Time { return now }
	spec := specWithOneRepo()
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Len(t, repo.names(), 2)

	bad := &failingResolver{}
	l.resolver = bad
	l.syncSourceLocked(context.Background(), "src", spec)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 2, bad.calls)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 2, bad.calls, "the ref sits out this sync")
	require.Len(t, repo.names(), 2, "a ref in backoff keeps its stored skills")
}

func TestSyncSourceLocked_SuccessClearsBackoff(t *testing.T) {
	repo := newFakeSkillRepo()
	bad := &failingResolver{}
	now := time.Now()
	l := newReconcileLoader(repo, bad)
	l.nowFunc = func() time.Time { return now }
	spec := specWithOneRepo()
	l.syncSourceLocked(context.Background(), "src", spec)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 2, bad.calls)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 2, bad.calls, "backoff active after two failures")

	good := &retryResolver{commit: "abc", paths: []string{"skills/a"}}
	now = now.Add(refRetryMaxDelay)
	l.resolver = good
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 1, good.calls, "the ref is retried once the backoff expires")
	require.Len(t, repo.names(), 1)

	l.resolver = bad
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 3, bad.calls)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 4, bad.calls, "a success resets the backoff: a fresh failure retries immediately")
}

// recordingSourceRepo captures the status written for each source.
type recordingSourceRepo struct {
	noopSourceRepo
	mu       sync.Mutex
	statuses map[string][2]string
}

func newRecordingSourceRepo() *recordingSourceRepo {
	return &recordingSourceRepo{statuses: map[string][2]string{}}
}

func (r *recordingSourceRepo) Save(s sharedmodels.CatalogSource) (sharedmodels.CatalogSource, error) {
	name, status, msg := "", "", ""
	if attrs := s.GetAttributes(); attrs != nil && attrs.Name != nil {
		name = *attrs.Name
	}
	if props := s.GetProperties(); props != nil {
		for _, p := range *props {
			switch p.Name {
			case "status":
				if p.StringValue != nil {
					status = *p.StringValue
				}
			case "error":
				if p.StringValue != nil {
					msg = *p.StringValue
				}
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.statuses[name] = [2]string{status, msg}
	return s, nil
}

func (r *recordingSourceRepo) status(sourceID string) (string, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	got := r.statuses[sourceID]
	return got[0], got[1]
}

func TestSyncSourceLocked_BackoffIsPerSource(t *testing.T) {
	repo := newFakeSkillRepo()
	res := &failingResolver{}
	now := time.Now()
	l := newReconcileLoader(repo, res)
	l.nowFunc = func() time.Time { return now }
	spec := specWithOneRepo()

	l.syncSourceLocked(context.Background(), "src-a", spec)
	l.syncSourceLocked(context.Background(), "src-a", spec)
	require.Equal(t, 2, res.calls, "two consecutive failures put the ref in backoff")

	// The same repository and ref under a second source is a separate indexing
	// job: another source's failures must not hold this one back.
	l.syncSourceLocked(context.Background(), "src-b", spec)
	require.Equal(t, 3, res.calls, "src-b attempts its own copy of the ref")
}

func TestSyncSourceLocked_BackoffSurvivesAnotherSourceSync(t *testing.T) {
	repo := newFakeSkillRepo()
	res := &failingResolver{}
	now := time.Now()
	l := newReconcileLoader(repo, res)
	l.nowFunc = func() time.Time { return now }
	specA := &SkillSourceSpec{
		Repositories: []SkillRepository{{URL: "https://example.com/a.git", Refs: []string{"v1"}}},
	}
	specB := &SkillSourceSpec{
		Repositories: []SkillRepository{{URL: "https://example.com/a.git", Refs: []string{"v2"}}},
	}

	l.syncSourceLocked(context.Background(), "src-a", specA)
	l.syncSourceLocked(context.Background(), "src-a", specA)
	require.Equal(t, 2, res.calls, "two consecutive failures put src-a's ref in backoff")

	// src-b does not configure src-a's ref, so its prune pass must not drop the
	// backoff state that src-a is relying on.
	l.syncSourceLocked(context.Background(), "src-b", specB)
	require.Equal(t, 3, res.calls)

	now = now.Add(time.Second)
	l.syncSourceLocked(context.Background(), "src-a", specA)
	require.Equal(t, 3, res.calls, "src-a is still inside its backoff window")
}

func TestSyncSourceLocked_BackoffReportsErrorStatus(t *testing.T) {
	repo := newFakeSkillRepo()
	srcRepo := newRecordingSourceRepo()
	res := &failingResolver{}
	now := time.Now()
	l := newReconcileLoader(repo, res)
	l.services.CatalogSourceRepository = srcRepo
	l.nowFunc = func() time.Time { return now }
	spec := specWithOneRepo()

	l.syncSourceLocked(context.Background(), "src", spec)
	l.syncSourceLocked(context.Background(), "src", spec)
	l.syncSourceLocked(context.Background(), "src", spec)
	require.Equal(t, 2, res.calls, "the ref sits out this sync")

	status, msg := srcRepo.status("src")
	require.Equal(t, basecatalog.SourceStatusError, status,
		"a source whose only ref is backed off has not indexed successfully")
	require.Contains(t, msg, "backoff")
}
