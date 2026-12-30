package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	ErrRepoNotFound      = errors.New("repository not found")
	ErrRateLimitExceeded = errors.New("github api rate limit exceeded")
)

type GitHubService struct {
	client  *http.Client
	rdb     *redis.Client
	baseURL string
}

func NewGitHubService(rdb *redis.Client) *GitHubService {
	return &GitHubService{
		client:  &http.Client{Timeout: 10 * time.Second},
		rdb:     rdb,
		baseURL: "https://api.github.com",
	}
}

func (s *GitHubService) CheckRepoExists(fullName string) error {
	ctx := context.Background()
	cacheKey := "exists:" + fullName

	if s.rdb != nil {
		exists, err := s.rdb.Get(ctx, cacheKey).Result()
		if err == nil && exists == "true" {
			return nil
		}
	}

	resp, err := s.get("/repos/" + fullName)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrRepoNotFound
	}
	if err := checkStatus(resp); err != nil {
		return err
	}

	if s.rdb != nil {
		s.rdb.Set(ctx, cacheKey, "true", 1*time.Hour)
	}
	return nil
}

// GetLatestReleaseTag returns an empty tag when the repository has no releases.
func (s *GitHubService) GetLatestReleaseTag(fullName string) (string, error) {
	ctx := context.Background()
	cacheKey := "tag:" + fullName

	if s.rdb != nil {
		val, err := s.rdb.Get(ctx, cacheKey).Result()
		if err == nil {
			return val, nil
		}
	}

	resp, err := s.get("/repos/" + fullName + "/releases/latest")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if err := checkStatus(resp); err != nil {
		return "", err
	}

	var result struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}

	if s.rdb != nil && result.TagName != "" {
		s.rdb.Set(ctx, cacheKey, result.TagName, 10*time.Minute)
	}
	return result.TagName, nil
}

func (s *GitHubService) get(path string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, s.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return s.client.Do(req)
}

func checkStatus(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusForbidden, http.StatusTooManyRequests:
		return ErrRateLimitExceeded
	default:
		return fmt.Errorf("github api returned %s", resp.Status)
	}
}
