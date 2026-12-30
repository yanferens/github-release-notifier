package repository

import (
	"database/sql"
	"errors"
	"time"

	"github.com/yanferens/github-release-notifier.git/internal/model"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrAlreadySubscribed = errors.New("already subscribed")
)

type Repository interface {
	GetRepo(fullName string) (*model.Repository, error)
	Subscribe(email, fullName, currentTag, token string) error
	GetSubscriptionByToken(token string) (*model.Subscription, error)
	ConfirmSubscription(id int) error
	DeleteSubscription(token string) error
	GetSubscriptionsByEmail(email string) ([]string, error)

	GetAllRepositories() ([]model.Repository, error)
	RecordRelease(repo model.Repository, tag string) error

	ClaimEmails(limit, maxAttempts int, lease time.Duration) ([]model.OutboxEmail, error)
	DeleteEmail(id int64) error
	RescheduleEmail(id int64, delay time.Duration, reason string) error
}

type postgresRepo struct {
	db *sql.DB
}

func NewPostgresRepo(db *sql.DB) Repository {
	return &postgresRepo{db: db}
}

func (r *postgresRepo) withinTx(fn func(tx *sql.Tx) error) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *postgresRepo) GetRepo(fullName string) (*model.Repository, error) {
	var repo model.Repository
	err := r.db.QueryRow(`SELECT id, full_name, last_seen_tag, updated_at FROM repositories WHERE full_name = $1`, fullName).
		Scan(&repo.ID, &repo.FullName, &repo.LastSeenTag, &repo.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &repo, nil
}

// Subscribe saves the subscription and queues its confirmation email in one
// transaction. For a repository nobody has followed yet, currentTag becomes the
// starting point, so the subscriber hears only about releases that come later.
func (r *postgresRepo) Subscribe(email, fullName, currentTag, token string) error {
	return r.withinTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO repositories (full_name, last_seen_tag) VALUES ($1, $2) ON CONFLICT (full_name) DO NOTHING`, fullName, currentTag)
		if err != nil {
			return err
		}

		var subID int
		err = tx.QueryRow(`
			INSERT INTO subscriptions (email, repository_id, token)
			SELECT $1, id, $3 FROM repositories WHERE full_name = $2
			ON CONFLICT (email, repository_id) DO NOTHING
			RETURNING id`, email, fullName, token).Scan(&subID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAlreadySubscribed
		}
		if err != nil {
			return err
		}

		_, err = tx.Exec(`INSERT INTO email_outbox (subscription_id, kind) VALUES ($1, $2)`, subID, string(model.EmailConfirmation))
		return err
	})
}

func (r *postgresRepo) GetSubscriptionByToken(token string) (*model.Subscription, error) {
	var sub model.Subscription
	err := r.db.QueryRow(`SELECT id, email, repository_id, token, is_confirmed, created_at FROM subscriptions WHERE token = $1`, token).
		Scan(&sub.ID, &sub.Email, &sub.RepositoryID, &sub.Token, &sub.IsConfirmed, &sub.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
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
	res, err := r.db.Exec(`DELETE FROM subscriptions WHERE token = $1`, token)
	if err != nil {
		return err
	}
	deleted, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if deleted == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *postgresRepo) GetSubscriptionsByEmail(email string) ([]string, error) {
	rows, err := r.db.Query(`
		SELECT r.full_name
		FROM subscriptions s
		JOIN repositories r ON s.repository_id = r.id
		WHERE s.email = $1 AND s.is_confirmed = TRUE
		ORDER BY r.full_name`, email)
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
	return repos, rows.Err()
}

func (r *postgresRepo) GetAllRepositories() ([]model.Repository, error) {
	rows, err := r.db.Query(`SELECT id, full_name, last_seen_tag FROM repositories ORDER BY id`)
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
	return repos, rows.Err()
}

// RecordRelease moves the repository to the new tag and queues an email for every
// confirmed subscriber in one transaction: either both happen or neither does.
// The old tag in the condition keeps two instances from announcing a release twice.
func (r *postgresRepo) RecordRelease(repo model.Repository, tag string) error {
	return r.withinTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`
			UPDATE repositories SET last_seen_tag = $1, updated_at = CURRENT_TIMESTAMP
			WHERE id = $2 AND last_seen_tag = $3`, tag, repo.ID, repo.LastSeenTag)
		if err != nil {
			return err
		}
		if updated, err := res.RowsAffected(); err != nil || updated == 0 {
			return err
		}

		_, err = tx.Exec(`
			INSERT INTO email_outbox (subscription_id, kind, tag)
			SELECT id, $1, $2 FROM subscriptions
			WHERE repository_id = $3 AND is_confirmed = TRUE
			ON CONFLICT (subscription_id, kind, tag) DO NOTHING`, string(model.EmailRelease), tag, repo.ID)
		return err
	})
}

// ClaimEmails takes emails that are due and hides them for the lease time. If the
// service stops before the email is sent, it becomes available again afterwards.
func (r *postgresRepo) ClaimEmails(limit, maxAttempts int, lease time.Duration) ([]model.OutboxEmail, error) {
	rows, err := r.db.Query(`
		WITH due AS (
			SELECT id FROM email_outbox
			WHERE next_attempt_at <= CURRENT_TIMESTAMP AND attempts < $2
			ORDER BY next_attempt_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE email_outbox o
		SET attempts = o.attempts + 1, next_attempt_at = CURRENT_TIMESTAMP + $3 * INTERVAL '1 second'
		FROM due, subscriptions s, repositories r
		WHERE o.id = due.id AND s.id = o.subscription_id AND r.id = s.repository_id
		RETURNING o.id, o.kind, s.email, r.full_name, o.tag, s.token, o.attempts`, limit, maxAttempts, lease.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var emails []model.OutboxEmail
	for rows.Next() {
		var e model.OutboxEmail
		if err := rows.Scan(&e.ID, &e.Kind, &e.To, &e.RepoName, &e.Tag, &e.Token, &e.Attempts); err != nil {
			return nil, err
		}
		emails = append(emails, e)
	}
	return emails, rows.Err()
}

func (r *postgresRepo) DeleteEmail(id int64) error {
	_, err := r.db.Exec(`DELETE FROM email_outbox WHERE id = $1`, id)
	return err
}

func (r *postgresRepo) RescheduleEmail(id int64, delay time.Duration, reason string) error {
	_, err := r.db.Exec(`
		UPDATE email_outbox SET next_attempt_at = CURRENT_TIMESTAMP + $2 * INTERVAL '1 second', last_error = $3
		WHERE id = $1`, id, delay.Seconds(), reason)
	return err
}
