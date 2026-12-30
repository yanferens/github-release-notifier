package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/yanferens/github-release-notifier.git/internal/model"
	"github.com/yanferens/github-release-notifier.git/internal/repository"
	"github.com/yanferens/github-release-notifier.git/internal/service"
)

type fakeStore struct {
	subscribeErr error
	confirmed    bool
}

func (f *fakeStore) Subscribe(_, _, _ string) error {
	return f.subscribeErr
}

func (f *fakeStore) GetSubscriptionByToken(token string) (*model.Subscription, error) {
	if token != "good" {
		return nil, repository.ErrNotFound
	}
	return &model.Subscription{ID: 1}, nil
}

func (f *fakeStore) ConfirmSubscription(int) error {
	f.confirmed = true
	return nil
}

func (f *fakeStore) DeleteSubscription(token string) error {
	if token != "good" {
		return repository.ErrNotFound
	}
	return nil
}

func (f *fakeStore) GetSubscriptionsByEmail(string) ([]string, error) { return nil, nil }

type fakeGitHub struct{ err error }

func (f fakeGitHub) CheckRepoExists(string) error { return f.err }

func subscribe(store *fakeStore, github fakeGitHub, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	NewHandler(store, github).Subscribe(w, httptest.NewRequest(http.MethodPost, "/api/subscribe", strings.NewReader(body)))
	return w
}

func TestSubscribeStatuses(t *testing.T) {
	const valid = `{"email":"user@example.com","repo":"acme/tool"}`
	tests := []struct {
		name   string
		body   string
		store  *fakeStore
		github fakeGitHub
		want   int
	}{
		{"created", valid, &fakeStore{}, fakeGitHub{}, http.StatusCreated},
		{"bad json", `{`, &fakeStore{}, fakeGitHub{}, http.StatusBadRequest},
		{"bad repo", `{"email":"user@example.com","repo":"acme"}`, &fakeStore{}, fakeGitHub{}, http.StatusBadRequest},
		{"unknown repo", valid, &fakeStore{}, fakeGitHub{service.ErrRepoNotFound}, http.StatusNotFound},
		{"rate limit", valid, &fakeStore{}, fakeGitHub{service.ErrRateLimitExceeded}, http.StatusTooManyRequests},
		{"duplicate", valid, &fakeStore{subscribeErr: repository.ErrAlreadySubscribed}, fakeGitHub{}, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, subscribe(tt.store, tt.github, tt.body).Code)
		})
	}
}

func TestLinksFromEmails(t *testing.T) {
	store := &fakeStore{}
	h := NewHandler(store, fakeGitHub{})
	open := func(handler http.HandlerFunc, token string) int {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.SetPathValue("token", token)
		w := httptest.NewRecorder()
		handler(w, r)
		return w.Code
	}

	assert.Equal(t, http.StatusNotFound, open(h.Confirm, "bad"))
	assert.False(t, store.confirmed)
	assert.Equal(t, http.StatusOK, open(h.Confirm, "good"))
	assert.True(t, store.confirmed)
	assert.Equal(t, http.StatusOK, open(h.Unsubscribe, "good"))
	assert.Equal(t, http.StatusNotFound, open(h.Unsubscribe, "bad"))
}
