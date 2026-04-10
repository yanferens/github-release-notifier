package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
)

var (
	ErrRepoNotFound      = errors.New("repository not found")
	ErrRateLimitExceeded = errors.New("github api rate limit exceeded")
)

type GithubClient struct {
	client *http.Client
}

func NewGithubClient() *GithubClient {
	return &GithubClient{
		client: &http.Client{},
	}
}

func (g *GithubClient) CheckRepoExists(fullName string) error {
	url := fmt.Sprintf("https://api.github.com/repos/%s", fullName)
	req, _ := http.NewRequest(http.MethodGet, url, nil)

	g.addHeaders(req)

	resp, err := g.client.Do(req)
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
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code from github: %d", resp.StatusCode)
	}

	return nil
}

func (g *GithubClient) GetLatestReleaseTag(fullName string) (string, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", fullName)
	req, _ := http.NewRequest(http.MethodGet, url, nil)

	g.addHeaders(req)

	resp, err := g.client.Do(req)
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

	return result.TagName, nil
}

func (g *GithubClient) addHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}
