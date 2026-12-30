package outbox

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/yanferens/github-release-notifier.git/internal/model"
)

type fakeStore struct {
	mu          sync.Mutex
	queue       []model.OutboxEmail
	deleted     []int64
	rescheduled map[int64]time.Duration
}

func (f *fakeStore) ClaimEmails(int, int, time.Duration) ([]model.OutboxEmail, error) {
	return f.queue, nil
}

func (f *fakeStore) DeleteEmail(id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, id)
	return nil
}

func (f *fakeStore) RescheduleEmail(id int64, delay time.Duration, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rescheduled[id] = delay
	return nil
}

type fakeNotifier struct{}

func (fakeNotifier) SendConfirmationEmail(string, string) error { return nil }

func (fakeNotifier) SendReleaseNotification(to, _, _ string) error {
	if to == "broken@example.com" {
		return errors.New("mailbox unavailable")
	}
	return nil
}

func TestDispatchDeletesSentAndReschedulesFailed(t *testing.T) {
	store := &fakeStore{rescheduled: map[int64]time.Duration{}, queue: []model.OutboxEmail{
		{ID: 1, Kind: model.EmailConfirmation, To: "a@example.com", Attempts: 1},
		{ID: 2, Kind: model.EmailRelease, To: "b@example.com", Attempts: 1},
		{ID: 3, Kind: model.EmailRelease, To: "broken@example.com", Attempts: 3},
		{ID: 4, Kind: "unknown", To: "c@example.com", Attempts: 1},
	}}

	assert.Equal(t, 4, NewDispatcher(store, fakeNotifier{}).dispatch())

	assert.ElementsMatch(t, []int64{1, 2}, store.deleted)
	assert.Equal(t, map[int64]time.Duration{3: 4 * time.Minute, 4: time.Minute}, store.rescheduled)
}

func TestRetryDelayDoublesUpToTheLimit(t *testing.T) {
	assert.Equal(t, time.Minute, retryDelay(1))
	assert.Equal(t, 2*time.Minute, retryDelay(2))
	assert.Equal(t, 64*time.Minute, retryDelay(7))
	assert.Equal(t, maxDelay, retryDelay(8))
}
