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
	client *http.Client
	rdb    *redis.Client
}

func NewGitHubService(rdb *redis.Client) *GitHubService {
	return &GitHubService{
		client: &http.Client{Timeout: 10 * time.Second},
		rdb:    rdb,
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

	url := fmt.Sprintf("https://api.github.com/repos/%s", fullName)
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	s.addHeaders(req)

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrRepoNotFound
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return ErrRateLimitExceeded
	}

	if s.rdb != nil && resp.StatusCode == http.StatusOK {
		s.rdb.Set(ctx, cacheKey, "true", 1*time.Hour)
	}

	return nil
}

func (s *GitHubService) GetLatestReleaseTag(fullName string) (string, error) {
	ctx := context.Background()
	cacheKey := "tag:" + fullName

	if s.rdb != nil {
		val, err := s.rdb.Get(ctx, cacheKey).Result()
		if err == nil {
			return val, nil
		}
	}

	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", fullName)
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	s.addHeaders(req)

	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return "", ErrRateLimitExceeded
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

func (s *GitHubService) addHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}
