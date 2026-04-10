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
	"github.com/yanferens/github-release-notifier.git/internal/notifier"
	"github.com/yanferens/github-release-notifier.git/internal/repository"
	"github.com/yanferens/github-release-notifier.git/internal/service"
)

type Handler struct {
	repo          repository.Repository
	githubService *service.GitHubService
	notifier      notifier.Notifier
}

func NewHandler(repo repository.Repository, gc *service.GitHubService, n notifier.Notifier) *Handler {
	return &Handler{
		repo:          repo,
		githubService: gc,
		notifier:      n,
	}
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

	err := h.githubService.CheckRepoExists(req.Repo)
	if err != nil {
		if errors.Is(err, service.ErrRepoNotFound) {
			http.Error(w, "Repository not found on GitHub", http.StatusNotFound)
			return
		}
		if errors.Is(err, service.ErrRateLimitExceeded) {
			http.Error(w, "GitHub API rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	dbRepo, err := h.repo.GetOrCreateRepo(req.Repo)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	token := generateToken()
	sub := &model.Subscription{
		Email:        req.Email,
		RepositoryID: dbRepo.ID,
		Token:        token,
	}

	if err := h.repo.CreateSubscription(sub); err != nil {
		http.Error(w, "Subscription already exists or database error", http.StatusConflict)
		return
	}

	service.SubscriptionsTotal.Inc()

	go func() {
		err := h.notifier.SendConfirmationEmail(req.Email, token)
		if err != nil {
			log.Printf("Error sending email: %v", err)
		}
	}()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Subscription created! Please check your email to confirm.",
	})
}

func (h *Handler) Confirm(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")

	sub, err := h.repo.GetSubscriptionByToken(token)
	if err != nil {
		http.Error(w, "Invalid or expired token", http.StatusNotFound)
		return
	}

	if err := h.repo.ConfirmSubscription(sub.ID); err != nil {
		http.Error(w, "Failed to confirm subscription", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("Subscription successfully confirmed!"))
}

func (h *Handler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")

	if err := h.repo.DeleteSubscription(token); err != nil {
		http.Error(w, "Failed to unsubscribe or token not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusOK)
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
		http.Error(w, "Database error", http.StatusInternalServerError)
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

func generateToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
