package repository

import (
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yanferens/github-release-notifier.git/internal/model"
)

const (
	testLease       = time.Minute
	testMaxAttempts = 8
)

// newTestRepo needs an empty PostgreSQL database, its address is in TEST_DATABASE_URL.
func newTestRepo(t *testing.T) (Repository, *sql.DB) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", url)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })

	driver, err := postgres.WithInstance(db, &postgres.Config{})
	require.NoError(t, err)
	m, err := migrate.NewWithDatabaseInstance("file://../../migrations", "postgres", driver)
	require.NoError(t, err)
	if err := m.Up(); err != nil {
		require.ErrorIs(t, err, migrate.ErrNoChange)
	}
	_, err = db.Exec(`TRUNCATE repositories, subscriptions, email_outbox RESTART IDENTITY`)
	require.NoError(t, err)
	return NewPostgresRepo(db), db
}

func claim(t *testing.T, repo Repository) []model.OutboxEmail {
	t.Helper()
	emails, err := repo.ClaimEmails(10, testMaxAttempts, testLease)
	require.NoError(t, err)
	return emails
}

func confirm(t *testing.T, repo Repository, token string) {
	t.Helper()
	sub, err := repo.GetSubscriptionByToken(token)
	require.NoError(t, err)
	require.NoError(t, repo.ConfirmSubscription(sub.ID))
}

func TestSubscriptionLifecycle(t *testing.T) {
	repo, _ := newTestRepo(t)

	require.NoError(t, repo.Subscribe("a@example.com", "acme/tool", "v1", "token-a"))
	assert.ErrorIs(t, repo.Subscribe("a@example.com", "acme/tool", "v1", "token-b"), ErrAlreadySubscribed)

	emails := claim(t, repo)
	require.Len(t, emails, 1, "a repeated subscription must not send a second email")
	assert.Equal(t, model.OutboxEmail{ID: emails[0].ID, Kind: model.EmailConfirmation, To: "a@example.com", RepoName: "acme/tool", Token: "token-a", Attempts: 1}, emails[0])

	subs, err := repo.GetSubscriptionsByEmail("a@example.com")
	require.NoError(t, err)
	assert.Empty(t, subs, "not confirmed yet")
	confirm(t, repo, "token-a")
	subs, err = repo.GetSubscriptionsByEmail("a@example.com")
	require.NoError(t, err)
	assert.Equal(t, []string{"acme/tool"}, subs)

	require.NoError(t, repo.DeleteSubscription("token-a"))
	assert.ErrorIs(t, repo.DeleteSubscription("token-a"), ErrNotFound)
	_, err = repo.GetSubscriptionByToken("token-a")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestRecordReleaseQueuesOneEmailPerConfirmedSubscriber(t *testing.T) {
	repo, db := newTestRepo(t)
	require.NoError(t, repo.Subscribe("a@example.com", "acme/tool", "v1", "token-a"))
	require.NoError(t, repo.Subscribe("b@example.com", "acme/tool", "v1", "token-b"))
	confirm(t, repo, "token-a")
	_, err := db.Exec(`DELETE FROM email_outbox`)
	require.NoError(t, err)

	before, err := repo.GetRepo("acme/tool")
	require.NoError(t, err)
	assert.Equal(t, "v1", before.LastSeenTag)

	require.NoError(t, repo.RecordRelease(*before, "v2"))
	require.NoError(t, repo.RecordRelease(*before, "v2"), "a second instance with the old tag changes nothing")

	emails := claim(t, repo)
	require.Len(t, emails, 1)
	assert.Equal(t, "a@example.com", emails[0].To)
	assert.Equal(t, model.EmailRelease, emails[0].Kind)
	assert.Equal(t, "v2", emails[0].Tag)

	after, err := repo.GetRepo("acme/tool")
	require.NoError(t, err)
	assert.Equal(t, "v2", after.LastSeenTag)
}

func TestOutboxLeaseRetryAndLimit(t *testing.T) {
	repo, db := newTestRepo(t)
	require.NoError(t, repo.Subscribe("a@example.com", "acme/tool", "v1", "token-a"))

	first := claim(t, repo)
	require.Len(t, first, 1)
	assert.Empty(t, claim(t, repo), "a claimed email is hidden for the lease time")

	require.NoError(t, repo.RescheduleEmail(first[0].ID, 0, "mail server is down"))
	second := claim(t, repo)
	require.Len(t, second, 1)
	assert.Equal(t, 2, second[0].Attempts)

	_, err := db.Exec(`UPDATE email_outbox SET attempts = $1, next_attempt_at = CURRENT_TIMESTAMP`, testMaxAttempts)
	require.NoError(t, err)
	assert.Empty(t, claim(t, repo), "the service gives up after the last attempt")
}

func TestUnsubscribeRemovesQueuedEmails(t *testing.T) {
	repo, db := newTestRepo(t)
	require.NoError(t, repo.Subscribe("a@example.com", "acme/tool", "v1", "token-a"))
	require.NoError(t, repo.DeleteSubscription("token-a"))

	var queued int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM email_outbox`).Scan(&queued))
	assert.Zero(t, queued)
}
