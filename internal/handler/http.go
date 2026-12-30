package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"regexp"

	"github.com/yanferens/github-release-notifier.git/internal/model"
	"github.com/yanferens/github-release-notifier.git/internal/repository"
	"github.com/yanferens/github-release-notifier.git/internal/service"
)

var repoNamePattern = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

const maxEmailLength = 254

type Store interface {
	GetRepo(fullName string) (*model.Repository, error)
	Subscribe(email, fullName, currentTag, token string) error
	GetSubscriptionByToken(token string) (*model.Subscription, error)
	ConfirmSubscription(id int) error
	DeleteSubscription(token string) error
	GetSubscriptionsByEmail(email string) ([]string, error)
}

type GitHub interface {
	CheckRepoExists(fullName string) error
	GetLatestReleaseTag(fullName string) (string, error)
}

type Handler struct {
	repo   Store
	github GitHub
}

func NewHandler(repo Store, github GitHub) *Handler {
	return &Handler{repo: repo, github: github}
}

func (h *Handler) Subscribe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
		Repo  string `json:"repo"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}
	if !validEmail(req.Email) {
		http.Error(w, "Invalid email address", http.StatusBadRequest)
		return
	}
	if !repoNamePattern.MatchString(req.Repo) {
		http.Error(w, "Invalid repository format. Expected owner/repo", http.StatusBadRequest)
		return
	}

	if err := h.github.CheckRepoExists(req.Repo); err != nil {
		writeGitHubError(w, err)
		return
	}

	currentTag, err := h.currentTag(req.Repo)
	if err != nil {
		writeGitHubError(w, err)
		return
	}

	err = h.repo.Subscribe(req.Email, req.Repo, currentTag, generateToken())
	if errors.Is(err, repository.ErrAlreadySubscribed) {
		http.Error(w, "Subscription already exists", http.StatusConflict)
		return
	}
	if err != nil {
		log.Printf("Error creating subscription: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	service.SubscriptionsTotal.Inc()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"message": "Subscription created! Please check your email to confirm.",
	})
}

// currentTag returns the release a new repository starts from. GitHub is asked only
// about repositories that nobody follows yet, for the others the scanner knows the tag.
func (h *Handler) currentTag(fullName string) (string, error) {
	repo, err := h.repo.GetRepo(fullName)
	if err == nil {
		return repo.LastSeenTag, nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return "", err
	}
	return h.github.GetLatestReleaseTag(fullName)
}

func (h *Handler) Confirm(w http.ResponseWriter, r *http.Request) {
	sub, err := h.repo.GetSubscriptionByToken(r.PathValue("token"))
	if errors.Is(err, repository.ErrNotFound) {
		writePage(w, http.StatusNotFound, "Link not found", "This confirmation link is invalid, or the subscription has been deleted.")
		return
	}
	if err == nil {
		err = h.repo.ConfirmSubscription(sub.ID)
	}
	if err != nil {
		log.Printf("Error confirming subscription: %v", err)
		writePage(w, http.StatusInternalServerError, "Something went wrong", "Please open the link again in a few minutes.")
		return
	}

	writePage(w, http.StatusOK, "Subscription confirmed", "You will get an email when a new release is published.")
}

func (h *Handler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	err := h.repo.DeleteSubscription(r.PathValue("token"))
	if errors.Is(err, repository.ErrNotFound) {
		writePage(w, http.StatusNotFound, "Link not found", "This subscription does not exist or has already been deleted.")
		return
	}
	if err != nil {
		log.Printf("Error deleting subscription: %v", err)
		writePage(w, http.StatusInternalServerError, "Something went wrong", "Please open the link again in a few minutes.")
		return
	}

	writePage(w, http.StatusOK, "You are unsubscribed", "There will be no more emails about this repository.")
}

func (h *Handler) GetSubscriptions(w http.ResponseWriter, r *http.Request) {
	email := r.URL.Query().Get("email")
	if email == "" {
		http.Error(w, "Email query parameter is required", http.StatusBadRequest)
		return
	}

	repos, err := h.repo.GetSubscriptionsByEmail(email)
	if err != nil {
		log.Printf("Error reading subscriptions: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if repos == nil {
		repos = []string{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"email":         email,
		"subscriptions": repos,
	})
}

func writeGitHubError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrRepoNotFound):
		http.Error(w, "Repository not found on GitHub", http.StatusNotFound)
	case errors.Is(err, service.ErrRateLimitExceeded):
		http.Error(w, "GitHub API rate limit exceeded", http.StatusTooManyRequests)
	default:
		log.Printf("Error checking the repository: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

// validEmail accepts a bare address only: "Name <a@b.c>" is valid for net/mail but not here.
func validEmail(email string) bool {
	if len(email) > maxEmailLength {
		return false
	}
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email
}

func generateToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
