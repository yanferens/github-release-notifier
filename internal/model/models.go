package model

import "time"

type Repository struct {
	ID          int       `json:"id"`
	FullName    string    `json:"full_name"`
	LastSeenTag string    `json:"last_seen_tag"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Subscription struct {
	ID           int       `json:"id"`
	Email        string    `json:"email"`
	RepositoryID int       `json:"repository_id"`
	Token        string    `json:"token"`
	IsConfirmed  bool      `json:"is_confirmed"`
	CreatedAt    time.Time `json:"created_at"`
}

type EmailKind string

const (
	EmailConfirmation EmailKind = "confirmation"
	EmailRelease      EmailKind = "release"
)

// OutboxEmail is a queued email together with the data needed to render it.
type OutboxEmail struct {
	ID       int64
	Kind     EmailKind
	To       string
	RepoName string
	Tag      string
	Token    string
	Attempts int
}
