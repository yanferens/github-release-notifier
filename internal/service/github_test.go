package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func newTestGitHub(t *testing.T, status int, body string) *GitHubService {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	s := NewGitHubService(nil)
	s.baseURL = server.URL
	return s
}

func TestGetLatestReleaseTag(t *testing.T) {
	tag, err := newTestGitHub(t, http.StatusOK, `{"tag_name":"v1.2.3"}`).GetLatestReleaseTag("acme/tool")
	assert.NoError(t, err)
	assert.Equal(t, "v1.2.3", tag)

	tag, err = newTestGitHub(t, http.StatusNotFound, "").GetLatestReleaseTag("acme/tool")
	assert.NoError(t, err)
	assert.Empty(t, tag, "a repository without releases is not an error")

	_, err = newTestGitHub(t, http.StatusForbidden, "").GetLatestReleaseTag("acme/tool")
	assert.ErrorIs(t, err, ErrRateLimitExceeded)

	_, err = newTestGitHub(t, http.StatusBadGateway, "{}").GetLatestReleaseTag("acme/tool")
	assert.Error(t, err, "an outage must not look like a repository without releases")
}

func TestCheckRepoExists(t *testing.T) {
	assert.NoError(t, newTestGitHub(t, http.StatusOK, "{}").CheckRepoExists("acme/tool"))
	assert.ErrorIs(t, newTestGitHub(t, http.StatusNotFound, "").CheckRepoExists("acme/tool"), ErrRepoNotFound)
	assert.ErrorIs(t, newTestGitHub(t, http.StatusTooManyRequests, "").CheckRepoExists("acme/tool"), ErrRateLimitExceeded)
	assert.Error(t, newTestGitHub(t, http.StatusInternalServerError, "").CheckRepoExists("acme/tool"))
}
