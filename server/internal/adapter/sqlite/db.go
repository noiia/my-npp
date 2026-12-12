// Package sqlite implements the app's storage ports. The schema is the one the Node version used,
// so an existing database keeps working.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"

	"newspaper/internal/domain"
)

// Edition, item and source ids are AUTOINCREMENT so a late source check can never hit another row.
const schema = `
CREATE TABLE IF NOT EXISTS users (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  username      TEXT NOT NULL,
  email         TEXT NOT NULL UNIQUE,
  password      TEXT NOT NULL,
  endpoint_salt TEXT NOT NULL,
  endpoint_key  TEXT NOT NULL UNIQUE,
  token_version INTEGER NOT NULL DEFAULT 0,
  policy        TEXT NOT NULL,
  created_at    TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS signups (
  email TEXT PRIMARY KEY, username TEXT NOT NULL, password TEXT NOT NULL,
  token_hash TEXT NOT NULL UNIQUE, expires_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS editions (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  date       TEXT NOT NULL,
  title      TEXT NOT NULL,
  intro      TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  UNIQUE (user_id, date)
);
CREATE TABLE IF NOT EXISTS items (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  edition_id  INTEGER NOT NULL REFERENCES editions(id) ON DELETE CASCADE,
  position    INTEGER NOT NULL,
  topic       TEXT NOT NULL,
  section     TEXT NOT NULL,
  subject     TEXT NOT NULL,
  title       TEXT NOT NULL,
  body        TEXT NOT NULL,
  severity    TEXT,
  unsupported TEXT
);
CREATE INDEX IF NOT EXISTS items_edition ON items(edition_id);
CREATE TABLE IF NOT EXISTS sources (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  item_id     INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE,
  position    INTEGER NOT NULL,
  url         TEXT NOT NULL,
  title       TEXT NOT NULL,
  quote       TEXT NOT NULL DEFAULT '',
  status      TEXT NOT NULL DEFAULT 'pending',
  site        TEXT,
  description TEXT,
  checked_at  TEXT
);
CREATE INDEX IF NOT EXISTS sources_item ON sources(item_id);

CREATE VIRTUAL TABLE IF NOT EXISTS items_fts USING fts5(title, body, subject, tokenize='unicode61 remove_diacritics 2');
CREATE TRIGGER IF NOT EXISTS items_ai AFTER INSERT ON items BEGIN
  INSERT INTO items_fts(rowid, title, body, subject) VALUES (new.id, new.title, new.body, new.subject);
END;
CREATE TRIGGER IF NOT EXISTS items_ad AFTER DELETE ON items BEGIN
  DELETE FROM items_fts WHERE rowid = old.id;
END;

CREATE TABLE IF NOT EXISTS subscriptions (
  endpoint TEXT PRIMARY KEY,
  user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  p256dh TEXT NOT NULL, auth TEXT NOT NULL, created_at TEXT NOT NULL
);
-- Alerts waiting to be sent (held during quiet hours).
CREATE TABLE IF NOT EXISTS outbox (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  date    TEXT NOT NULL,
  PRIMARY KEY (user_id, date)
);
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
`

type Store struct{ db *sql.DB }

// Open opens (or creates) the database. path may be ":memory:" for tests.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	// shortcut: one connection serialises every query; plenty for one container, add a read pool if it gets busy.
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(0)
	var old int
	_ = db.QueryRow("SELECT 1 FROM pragma_table_info('editions') WHERE name = 'date' AND pk = 1").Scan(&old)
	if old == 1 {
		db.Close()
		return nil, fmt.Errorf("%s comes from the single-user version. Move it away and start again", path)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// DB exposes the connection to tests.
func (s *Store) DB() *sql.DB { return s.db }

const isoMillis = "2006-01-02T15:04:05.000Z"

// iso formats times as the Node version did, so stored values compare as strings.
func iso(t time.Time) string { return t.UTC().Format(isoMillis) }

func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Setting returns a stored value, creating it with make on first use.
func (s *Store) Setting(ctx context.Context, key string, make func() (string, error)) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&v)
	if !errors.Is(err, sql.ErrNoRows) {
		return v, err
	}
	if v, err = make(); err != nil {
		return "", err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO settings VALUES (?, ?)", key, v)
	return v, err
}

func parsePolicy(raw string) domain.Policy {
	p := domain.DefaultPolicy()
	_ = json.Unmarshal([]byte(raw), &p) // written by SetPolicy only
	return p
}
