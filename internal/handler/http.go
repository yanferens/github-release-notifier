package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/yanferens/github-release-notifier.git/internal/model"
	"github.com/yanferens/github-release-notifier.git/internal/repository"
	"github.com/yanferens/github-release-notifier.git/internal/service"
)

type Store interface {
	Subscribe(email, fullName, token string) error
	GetSubscriptionByToken(token string) (*model.Subscription, error)
	ConfirmSubscription(id int) error
	DeleteSubscription(token string) error
	GetSubscriptionsByEmail(email string) ([]string, error)
}

type GitHub interface {
	CheckRepoExists(fullName string) error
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

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}
	parts := strings.Split(req.Repo, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		http.Error(w, "Invalid repository format. Expected owner/repo", http.StatusBadRequest)
		return
	}

	if err := h.github.CheckRepoExists(req.Repo); err != nil {
		writeGitHubError(w, err)
		return
	}

	err := h.repo.Subscribe(req.Email, req.Repo, generateToken())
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

func (h *Handler) Confirm(w http.ResponseWriter, r *http.Request) {
	sub, err := h.repo.GetSubscriptionByToken(r.PathValue("token"))
	if errors.Is(err, repository.ErrNotFound) {
		http.Error(w, "This confirmation link is invalid, or the subscription has been deleted.", http.StatusNotFound)
		return
	}
	if err == nil {
		err = h.repo.ConfirmSubscription(sub.ID)
	}
	if err != nil {
		log.Printf("Error confirming subscription: %v", err)
		http.Error(w, "Please open the link again in a few minutes.", http.StatusInternalServerError)
		return
	}

	_, _ = w.Write([]byte("Subscription successfully confirmed!"))
}

func (h *Handler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	err := h.repo.DeleteSubscription(r.PathValue("token"))
	if errors.Is(err, repository.ErrNotFound) {
		http.Error(w, "This subscription does not exist or has already been deleted.", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("Error deleting subscription: %v", err)
		http.Error(w, "Please open the link again in a few minutes.", http.StatusInternalServerError)
		return
	}

	_, _ = w.Write([]byte("Successfully unsubscribed."))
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

func generateToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
