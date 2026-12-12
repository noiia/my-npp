// Package app holds the use cases. It talks to the outside world only through the interfaces below,
// which the adapters implement.
package app

import (
	"context"
	"errors"
	"time"

	"newspaper/internal/domain"
)

type Mail struct{ Subject, Text, HTML string }

type Mailer interface {
	Send(ctx context.Context, to string, m Mail) error
}

type Subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// ErrGone is returned by a Pusher when the push service says the subscription no longer exists.
var ErrGone = errors.New("push subscription gone")

type Pusher interface {
	Push(ctx context.Context, s Subscription, payload []byte) error
}

type PageFetcher interface {
	Fetch(ctx context.Context, url string) (string, error)
}

type NewUser struct {
	Username, Email, PasswordHash, EndpointSalt, EndpointKey string
	Policy                                                   domain.Policy
}

type Signup struct {
	Email, Username, PasswordHash, TokenHash string
	ExpiresAt                                time.Time
}

type UserSummary struct {
	ID                         int64
	Username, Email, CreatedAt string
}

// Lookups return nil, nil when nothing matches.
type UserStore interface {
	UserByID(ctx context.Context, id int64) (*domain.User, error)
	UserByEmail(ctx context.Context, email string) (*domain.User, error)
	InsertUser(ctx context.Context, u NewUser) (int64, error)
	ListUsers(ctx context.Context) ([]UserSummary, error)
	SetPolicy(ctx context.Context, userID int64, p domain.Policy) error
	// SetPassword also revokes the user's sessions and publishing token.
	SetPassword(ctx context.Context, userID int64, hash string) error
	NextTokenVersion(ctx context.Context, userID int64) (int, error)
	// DeleteUser removes everything the user owns.
	DeleteUser(ctx context.Context, userID int64) error

	SaveSignup(ctx context.Context, s Signup) error
	SignupByToken(ctx context.Context, tokenHash string, now time.Time) (*Signup, error)
	// CompleteSignup consumes the signup and creates its user at once; ok is false if it was already used.
	CompleteSignup(ctx context.Context, tokenHash string, u NewUser) (id int64, ok bool, err error)

	CreateSession(ctx context.Context, tokenHash string, userID int64, expires time.Time) error
	SessionUser(ctx context.Context, tokenHash string, now time.Time) (*domain.User, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	PurgeAuth(ctx context.Context, now time.Time) error
}

type Saved struct {
	ID        int64
	Created   bool
	ExpiresAt string
}

type Query struct{ Q, Date, Subject string }

type SourceToCheck struct {
	ID         int64
	URL, Quote string
}

type ItemToCheck struct {
	ID          int64
	Title, Body string
	Sources     []SourceToCheck
}

type EditionStore interface {
	// SaveEdition replaces the user's edition of that date, keeping its creation time.
	SaveEdition(ctx context.Context, userID int64, e domain.EditionInput, retentionDays int, now time.Time) (Saved, error)
	Edition(ctx context.Context, userID int64, date string, now time.Time) (*Edition, error)
	ListEditions(ctx context.Context, userID int64, q Query, now time.Time) ([]Summary, error)
	Subjects(ctx context.Context, userID int64) ([]string, error)
	History(ctx context.Context, userID int64) ([]HistoryEdition, error)
	PurgeEditions(ctx context.Context, now time.Time) (int64, error)

	ItemsToCheck(ctx context.Context, editionID int64) ([]ItemToCheck, error)
	SaveSourceCheck(ctx context.Context, sourceID int64, status string, site, description *string, now time.Time) error
	// SaveUnsupported records facts no page confirmed; nil means none could be checked.
	SaveUnsupported(ctx context.Context, itemID int64, facts []string) error
}

type PendingAlert struct {
	UserID      int64
	Date, Email string
	Policy      domain.Policy
	EditionID   *int64 // nil once the edition is gone
	Title       string
}

type AlertStore interface {
	QueueAlert(ctx context.Context, userID int64, date string) error
	PendingAlerts(ctx context.Context) ([]PendingAlert, error)
	// ClaimAlert removes the alert from the queue; false means another flush already took it.
	ClaimAlert(ctx context.Context, userID int64, date string) (bool, error)
	Headlines(ctx context.Context, editionID int64) ([]domain.Headline, error)

	SaveSubscription(ctx context.Context, userID int64, s Subscription, now time.Time) error
	RemoveSubscription(ctx context.Context, userID int64, endpoint string) error
	SubscriptionsOf(ctx context.Context, userID int64) ([]Subscription, error)
}

type Store interface {
	UserStore
	EditionStore
	AlertStore
}
