package repository

import (
	"database/sql"
	"errors"
	"github.com/yanferens/github-release-notifier.git/internal/model"
)

type Repository interface {
	GetOrCreateRepo(fullName string) (*model.Repository, error)
	CreateSubscription(sub *model.Subscription) error
	GetSubscriptionByToken(token string) (*model.Subscription, error)
	ConfirmSubscription(id int) error
	DeleteSubscription(token string) error
	GetSubscriptionsByEmail(email string) ([]string, error)
	GetAllRepositories() ([]model.Repository, error)
	UpdateLastSeenTag(repoID int, tag string) error
	GetEmailsForRepo(repoID int) ([]string, error)
}

type postgresRepo struct {
	db *sql.DB
}

func NewPostgresRepo(db *sql.DB) Repository {
	return &postgresRepo{db: db}
}

func (r *postgresRepo) GetOrCreateRepo(fullName string) (*model.Repository, error) {
	var repo model.Repository

	query := `SELECT id, full_name, last_seen_tag, updated_at FROM repositories WHERE full_name = $1`
	err := r.db.QueryRow(query, fullName).Scan(&repo.ID, &repo.FullName, &repo.LastSeenTag, &repo.UpdatedAt)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {

			insertQuery := `INSERT INTO repositories (full_name) VALUES ($1) RETURNING id, full_name, last_seen_tag, updated_at`
			err = r.db.QueryRow(insertQuery, fullName).Scan(&repo.ID, &repo.FullName, &repo.LastSeenTag, &repo.UpdatedAt)
			if err != nil {
				return nil, err
			}
			return &repo, nil
		}
		return nil, err
	}

	return &repo, nil
}

func (r *postgresRepo) CreateSubscription(sub *model.Subscription) error {
	query := `
		INSERT INTO subscriptions (email, repository_id, token) 
		VALUES ($1, $2, $3) 
		RETURNING id, created_at`

	return r.db.QueryRow(query, sub.Email, sub.RepositoryID, sub.Token).Scan(&sub.ID, &sub.CreatedAt)
}

func (r *postgresRepo) GetSubscriptionByToken(token string) (*model.Subscription, error) {
	var sub model.Subscription
	query := `SELECT id, email, repository_id, token, is_confirmed FROM subscriptions WHERE token = $1`

	err := r.db.QueryRow(query, token).Scan(&sub.ID, &sub.Email, &sub.RepositoryID, &sub.Token, &sub.IsConfirmed)
	if err != nil {
		return nil, err
	}
	return &sub, nil
}

func (r *postgresRepo) ConfirmSubscription(id int) error {
	_, err := r.db.Exec(`UPDATE subscriptions SET is_confirmed = TRUE WHERE id = $1`, id)
	return err
}

func (r *postgresRepo) DeleteSubscription(token string) error {
	_, err := r.db.Exec(`DELETE FROM subscriptions WHERE token = $1`, token)
	return err
}

func (r *postgresRepo) GetSubscriptionsByEmail(email string) ([]string, error) {
	query := `
		SELECT r.full_name 
		FROM subscriptions s
		JOIN repositories r ON s.repository_id = r.id
		WHERE s.email = $1 AND s.is_confirmed = TRUE`

	rows, err := r.db.Query(query, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var repos []string
	for rows.Next() {
		var repoName string
		if err := rows.Scan(&repoName); err != nil {
			return nil, err
		}
		repos = append(repos, repoName)
	}
	return repos, nil
}

func (r *postgresRepo) GetAllRepositories() ([]model.Repository, error) {
	rows, err := r.db.Query(`SELECT id, full_name, last_seen_tag FROM repositories`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var repos []model.Repository
	for rows.Next() {
		var repo model.Repository
		if err := rows.Scan(&repo.ID, &repo.FullName, &repo.LastSeenTag); err != nil {
			return nil, err
		}
		repos = append(repos, repo)
	}
	return repos, nil
}

func (r *postgresRepo) UpdateLastSeenTag(repoID int, tag string) error {
	_, err := r.db.Exec(`UPDATE repositories SET last_seen_tag = $1, updated_at = CURRENT_TIMESTAMP WHERE id = $2`, tag, repoID)
	return err
}

func (r *postgresRepo) GetEmailsForRepo(repoID int) ([]string, error) {
	rows, err := r.db.Query(`SELECT email FROM subscriptions WHERE repository_id = $1 AND is_confirmed = TRUE`, repoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var emails []string
	for rows.Next() {
		var email string
		if err := rows.Scan(&email); err != nil {
			return nil, err
		}
		emails = append(emails, email)
	}
	return emails, nil
}
