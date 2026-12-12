package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"newspaper/internal/app"
	"newspaper/internal/domain"
)

const userColumns = "u.id, u.username, u.email, u.password, u.endpoint_key, u.token_version, u.policy"

func (s *Store) user(ctx context.Context, query string, args ...any) (*domain.User, error) {
	var u domain.User
	var policy string
	err := s.db.QueryRowContext(ctx, query, args...).
		Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.EndpointKey, &u.TokenVersion, &policy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.Policy = parsePolicy(policy)
	return &u, nil
}

func (s *Store) UserByID(ctx context.Context, id int64) (*domain.User, error) {
	return s.user(ctx, "SELECT "+userColumns+" FROM users u WHERE id = ?", id)
}

func (s *Store) UserByEmail(ctx context.Context, email string) (*domain.User, error) {
	return s.user(ctx, "SELECT "+userColumns+" FROM users u WHERE email = ?", email)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func insertUser(ctx context.Context, db execer, u app.NewUser) (int64, error) {
	policy, _ := json.Marshal(u.Policy)
	res, err := db.ExecContext(ctx, `INSERT INTO users (username, email, password, endpoint_salt, endpoint_key, policy, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, u.Username, u.Email, u.PasswordHash, u.EndpointSalt, u.EndpointKey, string(policy), iso(time.Now()))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) InsertUser(ctx context.Context, u app.NewUser) (int64, error) {
	return insertUser(ctx, s.db, u)
}

func (s *Store) ListUsers(ctx context.Context) ([]app.UserSummary, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, username, email, created_at FROM users ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []app.UserSummary
	for rows.Next() {
		var u app.UserSummary
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) SetPolicy(ctx context.Context, userID int64, p domain.Policy) error {
	policy, _ := json.Marshal(p)
	_, err := s.db.ExecContext(ctx, "UPDATE users SET policy = ? WHERE id = ?", string(policy), userID)
	return err
}

func (s *Store) SetPassword(ctx context.Context, userID int64, hash string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE users SET password = ?, token_version = token_version + 1 WHERE id = ?", hash, userID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", userID)
		return err
	})
}

func (s *Store) NextTokenVersion(ctx context.Context, userID int64) (int, error) {
	var v int
	err := s.db.QueryRowContext(ctx, "UPDATE users SET token_version = token_version + 1 WHERE id = ? RETURNING token_version", userID).Scan(&v)
	return v, err
}

func (s *Store) DeleteUser(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", userID) // cascades to everything they own
	return err
}

func (s *Store) SaveSignup(ctx context.Context, su app.Signup) error {
	_, err := s.db.ExecContext(ctx, "INSERT OR REPLACE INTO signups VALUES (?, ?, ?, ?, ?)",
		su.Email, su.Username, su.PasswordHash, su.TokenHash, iso(su.ExpiresAt))
	return err
}

func (s *Store) SignupByToken(ctx context.Context, tokenHash string, now time.Time) (*app.Signup, error) {
	var su app.Signup
	err := s.db.QueryRowContext(ctx, "SELECT email, username, password, token_hash FROM signups WHERE token_hash = ? AND expires_at > ?",
		tokenHash, iso(now)).Scan(&su.Email, &su.Username, &su.PasswordHash, &su.TokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &su, err
}

func (s *Store) CompleteSignup(ctx context.Context, tokenHash string, u app.NewUser) (id int64, ok bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM signups WHERE token_hash = ?", tokenHash)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		ok = true
		id, err = insertUser(ctx, tx, u)
		return err
	})
	return id, ok, err
}

func (s *Store) CreateSession(ctx context.Context, tokenHash string, userID int64, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO sessions VALUES (?, ?, ?)", tokenHash, userID, iso(expires))
	return err
}

func (s *Store) SessionUser(ctx context.Context, tokenHash string, now time.Time) (*domain.User, error) {
	return s.user(ctx, "SELECT "+userColumns+` FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, tokenHash, iso(now))
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", tokenHash)
	return err
}

func (s *Store) PurgeAuth(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", iso(now)); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM signups WHERE expires_at <= ?", iso(now))
	return err
}
