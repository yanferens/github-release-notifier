package scanner

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/yanferens/github-release-notifier.git/internal/model"
)

type fakeStore struct {
	repos    []model.Repository
	err      error
	recorded map[string]string
}

func (f *fakeStore) GetAllRepositories() ([]model.Repository, error) { return f.repos, f.err }

func (f *fakeStore) RecordRelease(repo model.Repository, tag string) error {
	f.recorded[repo.FullName] = tag
	return nil
}

type fakeGitHub map[string]string

func (f fakeGitHub) GetLatestReleaseTag(fullName string) (string, error) {
	tag, ok := f[fullName]
	if !ok {
		return "", errors.New("github is down")
	}
	return tag, nil
}

func TestScanRecordsOnlyNewReleases(t *testing.T) {
	store := &fakeStore{recorded: map[string]string{}, repos: []model.Repository{
		{ID: 1, FullName: "broken/repo", LastSeenTag: "v1"},
		{ID: 2, FullName: "golang/go", LastSeenTag: "v1.0.0"},
		{ID: 3, FullName: "same/tag", LastSeenTag: "v3"},
		{ID: 4, FullName: "no/releases"},
		{ID: 5, FullName: "first/release"},
	}}
	github := fakeGitHub{"golang/go": "v2.0.0", "same/tag": "v3", "no/releases": "", "first/release": "v0.1.0"}

	NewScanner(store, github).scan(context.Background())

	assert.Equal(t, map[string]string{"golang/go": "v2.0.0", "first/release": "v0.1.0"}, store.recorded)
}

func TestScanStopsWhenTheStoreFailsOrTheServiceShutsDown(t *testing.T) {
	store := &fakeStore{recorded: map[string]string{}, err: errors.New("database is down")}
	NewScanner(store, fakeGitHub{}).scan(context.Background())
	assert.Empty(t, store.recorded)

	store = &fakeStore{recorded: map[string]string{}, repos: []model.Repository{{FullName: "golang/go"}}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	NewScanner(store, fakeGitHub{"golang/go": "v1"}).scan(ctx)
	assert.Empty(t, store.recorded)
}
