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
