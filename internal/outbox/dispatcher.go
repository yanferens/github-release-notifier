// Package outbox delivers queued emails and retries the ones that failed.
package outbox

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/yanferens/github-release-notifier.git/internal/model"
	"github.com/yanferens/github-release-notifier.git/internal/notifier"
	"github.com/yanferens/github-release-notifier.git/internal/service"
)

const (
	batchSize   = 20
	workers     = 5
	maxAttempts = 8
	maxDelay    = 2 * time.Hour
	// The lease must outlast a whole batch: every send is limited by notifier.SendTimeout.
	lease = 5 * time.Minute
)

type Store interface {
	ClaimEmails(limit, maxAttempts int, lease time.Duration) ([]model.OutboxEmail, error)
	DeleteEmail(id int64) error
	RescheduleEmail(id int64, delay time.Duration, reason string) error
}

type Dispatcher struct {
	store    Store
	notifier notifier.Notifier
}

func NewDispatcher(store Store, n notifier.Notifier) *Dispatcher {
	return &Dispatcher{store: store, notifier: n}
}

// Run sends due emails until the context is cancelled and finishes the current batch.
func (d *Dispatcher) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		// A full batch means more emails may be waiting, so do not wait for the ticker.
		for ctx.Err() == nil && d.dispatch() == batchSize {
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (d *Dispatcher) dispatch() int {
	emails, err := d.store.ClaimEmails(batchSize, maxAttempts, lease)
	if err != nil {
		log.Printf("Outbox error: failed to claim emails: %v", err)
		return 0
	}

	var wg sync.WaitGroup
	slots := make(chan struct{}, workers)
	for _, email := range emails {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			d.deliver(email)
		}()
	}
	wg.Wait()
	return len(emails)
}

func (d *Dispatcher) deliver(email model.OutboxEmail) {
	if err := d.send(email); err != nil {
		service.EmailsTotal.WithLabelValues(string(email.Kind), "failed").Inc()
		delay := retryDelay(email.Attempts)
		log.Printf("Outbox: email %d failed, attempt %d of %d: %v", email.ID, email.Attempts, maxAttempts, err)
		if err := d.store.RescheduleEmail(email.ID, delay, err.Error()); err != nil {
			log.Printf("Outbox error: failed to reschedule email %d: %v", email.ID, err)
		}
		return
	}

	service.EmailsTotal.WithLabelValues(string(email.Kind), "sent").Inc()
	if err := d.store.DeleteEmail(email.ID); err != nil {
		log.Printf("Outbox error: failed to delete sent email %d: %v", email.ID, err)
	}
}

func (d *Dispatcher) send(email model.OutboxEmail) error {
	switch email.Kind {
	case model.EmailConfirmation:
		return d.notifier.SendConfirmation(email.To, email.RepoName, email.Token)
	case model.EmailRelease:
		return d.notifier.SendRelease(email.To, email.RepoName, email.Tag, email.Token)
	default:
		return fmt.Errorf("unknown email kind %q", email.Kind)
	}
}

// retryDelay grows from one minute and doubles after every failed attempt.
func retryDelay(attempt int) time.Duration {
	delay := time.Minute << max(attempt-1, 0)
	return min(delay, maxDelay)
}
