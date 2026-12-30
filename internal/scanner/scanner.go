package scanner

import (
	"context"
	"log"
	"time"

	"github.com/yanferens/github-release-notifier.git/internal/model"
)

type GithubClientAPI interface {
	GetLatestReleaseTag(fullName string) (string, error)
}

type Store interface {
	GetAllRepositories() ([]model.Repository, error)
	RecordRelease(repo model.Repository, tag string) error
}

// Scanner looks for new releases. It only queues emails, the outbox delivers them.
type Scanner struct {
	store        Store
	githubClient GithubClientAPI
}

func NewScanner(store Store, gc GithubClientAPI) *Scanner {
	return &Scanner{store: store, githubClient: gc}
}

// Run scans right away and then at every interval until the context is cancelled.
func (s *Scanner) Run(ctx context.Context, interval time.Duration) {
	log.Println("🔄 Scanner started...")
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		s.scan(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Scanner) scan(ctx context.Context) {
	repos, err := s.store.GetAllRepositories()
	if err != nil {
		log.Printf("Scanner error: failed to get repos: %v", err)
		return
	}

	for _, repo := range repos {
		if ctx.Err() != nil {
			return
		}

		latestTag, err := s.githubClient.GetLatestReleaseTag(repo.FullName)
		if err != nil {
			log.Printf("Scanner error getting tag for %s: %v", repo.FullName, err)
			continue
		}
		if latestTag == "" || latestTag == repo.LastSeenTag {
			continue
		}

		log.Printf("🌟 New release found for %s: %s (old: %s)", repo.FullName, latestTag, repo.LastSeenTag)
		if err := s.store.RecordRelease(repo, latestTag); err != nil {
			log.Printf("Scanner error recording the release of %s: %v", repo.FullName, err)
		}
	}
}
