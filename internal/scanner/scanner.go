package scanner

import (
	"log"
	"time"

	"github.com/yanferens/github-release-notifier.git/internal/notifier"
	"github.com/yanferens/github-release-notifier.git/internal/repository"
)

type GithubClientAPI interface {
	GetLatestReleaseTag(fullName string) (string, error)
}

type Scanner struct {
	repo         repository.Repository
	githubClient GithubClientAPI
	notifier     notifier.Notifier
}

func NewScanner(repo repository.Repository, gc GithubClientAPI, n notifier.Notifier) *Scanner {
	return &Scanner{
		repo:         repo,
		githubClient: gc,
		notifier:     n,
	}
}

func (s *Scanner) Start(interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		log.Println("🔄 Scanner started...")

		s.scan()

		for range ticker.C {
			s.scan()
		}
	}()
}

func (s *Scanner) scan() {
	repos, err := s.repo.GetAllRepositories()
	if err != nil {
		log.Printf("Scanner error: failed to get repos: %v", err)
		return
	}

	for _, repo := range repos {

		latestTag, err := s.githubClient.GetLatestReleaseTag(repo.FullName)
		if err != nil {
			log.Printf("Scanner error getting tag for %s: %v", repo.FullName, err)
			continue
		}

		if latestTag == "" || latestTag == repo.LastSeenTag {
			continue
		}

		log.Printf("🌟 New release found for %s: %s (old: %s)", repo.FullName, latestTag, repo.LastSeenTag)

		if err := s.repo.UpdateLastSeenTag(repo.ID, latestTag); err != nil {
			log.Printf("Scanner error updating tag for %s: %v", repo.FullName, err)
			continue
		}

		emails, err := s.repo.GetEmailsForRepo(repo.ID)
		if err != nil {
			log.Printf("Scanner error getting emails for %s: %v", repo.FullName, err)
			continue
		}

		for _, email := range emails {
			go s.notifier.SendReleaseNotification(email, repo.FullName, latestTag)
		}
	}
}
