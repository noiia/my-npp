package sqlite

import (
	"context"
	"database/sql"
	"time"

	"newspaper/internal/app"
	"newspaper/internal/domain"
)

func (s *Store) QueueAlert(ctx context.Context, userID int64, date string) error {
	_, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO outbox VALUES (?, ?)", userID, date)
	return err
}

func (s *Store) PendingAlerts(ctx context.Context) ([]app.PendingAlert, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT o.user_id, o.date, u.email, u.policy, e.id, coalesce(e.title, '')
		FROM outbox o JOIN users u ON u.id = o.user_id
		LEFT JOIN editions e ON e.user_id = o.user_id AND e.date = o.date`)
	return collect(rows, err, func(r *sql.Rows, p *app.PendingAlert) error {
		var policy string
		if err := r.Scan(&p.UserID, &p.Date, &p.Email, &policy, &p.EditionID, &p.Title); err != nil {
			return err
		}
		p.Policy = parsePolicy(policy)
		return nil
	})
}

func (s *Store) ClaimAlert(ctx context.Context, userID int64, date string) (bool, error) {
	res, err := s.db.ExecContext(ctx, "DELETE FROM outbox WHERE user_id = ? AND date = ?", userID, date)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (s *Store) Headlines(ctx context.Context, editionID int64) ([]domain.Headline, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT title, subject, severity FROM items WHERE edition_id = ? ORDER BY position", editionID)
	return collect(rows, err, func(r *sql.Rows, h *domain.Headline) error { return r.Scan(&h.Title, &h.Subject, &h.Severity) })
}

func (s *Store) SaveSubscription(ctx context.Context, userID int64, sub app.Subscription, now time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO subscriptions VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(endpoint) DO UPDATE SET user_id = excluded.user_id, p256dh = excluded.p256dh, auth = excluded.auth`,
			sub.Endpoint, userID, sub.Keys.P256dh, sub.Keys.Auth, iso(now)); err != nil {
			return err
		}
		// A handful of devices per person is plenty.
		_, err := tx.ExecContext(ctx, `DELETE FROM subscriptions WHERE user_id = ? AND endpoint NOT IN
			(SELECT endpoint FROM subscriptions WHERE user_id = ? ORDER BY created_at DESC LIMIT 10)`, userID, userID)
		return err
	})
}

func (s *Store) RemoveSubscription(ctx context.Context, userID int64, endpoint string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM subscriptions WHERE user_id = ? AND endpoint = ?", userID, endpoint)
	return err
}

func (s *Store) SubscriptionsOf(ctx context.Context, userID int64) ([]app.Subscription, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT endpoint, p256dh, auth FROM subscriptions WHERE user_id = ?", userID)
	return collect(rows, err, func(r *sql.Rows, sub *app.Subscription) error {
		return r.Scan(&sub.Endpoint, &sub.Keys.P256dh, &sub.Keys.Auth)
	})
}
