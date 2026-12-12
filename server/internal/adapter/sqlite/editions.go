package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"newspaper/internal/app"
	"newspaper/internal/domain"
)

// collect reads every row before returning. With a single connection, a query must be finished
// before the next one starts.
func collect[T any](rows *sql.Rows, err error, scan func(*sql.Rows, *T) error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) SaveEdition(ctx context.Context, userID int64, e domain.EditionInput, retentionDays int, now time.Time) (app.Saved, error) {
	var saved app.Saved
	err := s.tx(ctx, func(tx *sql.Tx) error {
		createdAt := iso(now)
		err := tx.QueryRowContext(ctx, "SELECT created_at FROM editions WHERE user_id = ? AND date = ?", userID, e.Date).Scan(&createdAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		saved.Created = errors.Is(err, sql.ErrNoRows)
		created, err := time.Parse(isoMillis, createdAt)
		if err != nil {
			return err
		}
		if e.RetentionDays != nil {
			retentionDays = *e.RetentionDays
		}
		saved.ExpiresAt = iso(created.AddDate(0, 0, retentionDays))
		if _, err := tx.ExecContext(ctx, "DELETE FROM editions WHERE user_id = ? AND date = ?", userID, e.Date); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO editions (user_id, date, title, intro, created_at, updated_at, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, userID, e.Date, e.Title, e.Intro, createdAt, iso(now), saved.ExpiresAt)
		if err != nil {
			return err
		}
		if saved.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		for i, it := range e.Items {
			res, err := tx.ExecContext(ctx, `INSERT INTO items (edition_id, position, topic, section, subject, title, body, severity)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, saved.ID, i, it.Topic, it.Section, it.Subject, it.Title, it.Body, it.Severity)
			if err != nil {
				return err
			}
			itemID, _ := res.LastInsertId()
			for j, src := range it.Sources {
				if _, err := tx.ExecContext(ctx, "INSERT INTO sources (item_id, position, url, title, quote) VALUES (?, ?, ?, ?, ?)",
					itemID, j, src.URL, src.Title, src.Quote); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return saved, err
}

func (s *Store) PurgeEditions(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, "DELETE FROM editions WHERE expires_at <= ?", iso(now))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) Edition(ctx context.Context, userID int64, date string, now time.Time) (*app.Edition, error) {
	var id int64
	e := app.Edition{Date: date}
	err := s.db.QueryRowContext(ctx, "SELECT id, title, intro, expires_at FROM editions WHERE user_id = ? AND date = ? AND expires_at > ?",
		userID, date, iso(now)).Scan(&id, &e.Title, &e.Intro, &e.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, topic, section, subject, title, body, severity, unsupported
		FROM items WHERE edition_id = ? ORDER BY position`, id)
	e.Items, err = collect(rows, err, func(r *sql.Rows, it *app.Item) error {
		var unsupported sql.NullString
		if err := r.Scan(&it.ID, &it.Topic, &it.Section, &it.Subject, &it.Title, &it.Body, &it.Severity, &unsupported); err != nil {
			return err
		}
		if unsupported.Valid {
			it.Unsupported = []string{}
			_ = json.Unmarshal([]byte(unsupported.String), &it.Unsupported)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range e.Items {
		it := &e.Items[i]
		var p app.Previous
		err := s.db.QueryRowContext(ctx, `SELECT p.date, i.title, i.body FROM items i JOIN editions p ON p.id = i.edition_id
			WHERE p.user_id = ? AND i.topic = ? AND p.date < ? ORDER BY p.date DESC LIMIT 1`, userID, it.Topic, date).Scan(&p.Date, &p.Title, &p.Body)
		if err == nil {
			it.Previous = &p
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		rows, err := s.db.QueryContext(ctx, "SELECT url, title, quote, status, site, description FROM sources WHERE item_id = ? ORDER BY position", it.ID)
		if it.Sources, err = collect(rows, err, func(r *sql.Rows, src *app.Source) error {
			return r.Scan(&src.URL, &src.Title, &src.Quote, &src.Status, &src.Site, &src.Description)
		}); err != nil {
			return nil, err
		}
	}
	return &e, nil
}

var wordRe = regexp.MustCompile(`[\p{L}\p{N}]+`)

// ftsQuery turns free text into an FTS5 prefix query without exposing its operators.
func ftsQuery(q string) string {
	words := wordRe.FindAllString(q, 12)
	for i, w := range words {
		words[i] = `"` + w + `"*`
	}
	return strings.Join(words, " AND ")
}

func (s *Store) ListEditions(ctx context.Context, userID int64, q app.Query, now time.Time) ([]app.Summary, error) {
	where := []string{"e.user_id = ?", "e.expires_at > ?"}
	args := []any{userID, iso(now)}
	match := ftsQuery(q.Q)
	if strings.TrimSpace(q.Q) != "" && match == "" {
		return []app.Summary{}, nil
	}
	subjectFilter := ""
	if q.Subject != "" {
		subjectFilter = "AND i.subject = ?"
	}
	if q.Date != "" {
		where = append(where, "e.date = ?")
		args = append(args, q.Date)
	}
	if q.Subject != "" {
		where = append(where, "EXISTS (SELECT 1 FROM items i WHERE i.edition_id = e.id AND i.subject = ?)")
		args = append(args, q.Subject)
	}
	if match != "" {
		where = append(where, `(e.title LIKE ? ESCAPE '\' OR e.date LIKE ? ESCAPE '\' OR EXISTS (SELECT 1 FROM items_fts
			JOIN items i ON i.id = items_fts.rowid WHERE items_fts MATCH ? AND i.edition_id = e.id `+subjectFilter+`))`)
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.TrimSpace(q.Q)) + "%"
		args = append(args, like, like, match)
		if q.Subject != "" {
			args = append(args, q.Subject)
		}
	}
	type row struct {
		id int64
		s  app.Summary
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id, date, title, intro, expires_at FROM editions e WHERE "+
		strings.Join(where, " AND ")+" ORDER BY date DESC LIMIT 30", args...)
	found, err := collect(rows, err, func(r *sql.Rows, v *row) error {
		return r.Scan(&v.id, &v.s.Date, &v.s.Title, &v.s.Intro, &v.s.ExpiresAt)
	})
	if err != nil {
		return nil, err
	}
	out := make([]app.Summary, 0, len(found))
	for _, f := range found {
		sum := f.s
		rows, err := s.db.QueryContext(ctx, "SELECT title, subject, severity FROM items WHERE edition_id = ? ORDER BY position", f.id)
		items, err := collect(rows, err, func(r *sql.Rows, h *domain.Headline) error { return r.Scan(&h.Title, &h.Subject, &h.Severity) })
		if err != nil {
			return nil, err
		}
		sum.ItemCount = len(items)
		sum.Subjects = []string{}
		for _, i := range items {
			if !slices.Contains(sum.Subjects, i.Subject) {
				sum.Subjects = append(sum.Subjects, i.Subject)
			}
		}
		sum.Headlines = items[:min(3, len(items))]
		sum.Matches = []app.Match{}
		if match != "" {
			hitArgs := []any{match, f.id}
			if q.Subject != "" {
				hitArgs = append(hitArgs, q.Subject)
			}
			rows, err := s.db.QueryContext(ctx, `SELECT i.title, i.subject, snippet(items_fts, 1, char(2), char(3), '…', 14)
				FROM items_fts JOIN items i ON i.id = items_fts.rowid
				WHERE items_fts MATCH ? AND i.edition_id = ? `+subjectFilter+` ORDER BY rank LIMIT 3`, hitArgs...)
			if sum.Matches, err = collect(rows, err, func(r *sql.Rows, m *app.Match) error {
				return r.Scan(&m.Title, &m.Subject, &m.Snippet)
			}); err != nil {
				return nil, err
			}
		}
		out = append(out, sum)
	}
	return out, nil
}

func (s *Store) Subjects(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT i.subject FROM items i JOIN editions e ON e.id = i.edition_id
		WHERE e.user_id = ? ORDER BY i.subject`, userID)
	return collect(rows, err, func(r *sql.Rows, v *string) error { return r.Scan(v) })
}

func (s *Store) History(ctx context.Context, userID int64) ([]app.HistoryEdition, error) {
	type row struct {
		id int64
		e  app.HistoryEdition
	}
	rows, err := s.db.QueryContext(ctx, "SELECT id, date, title FROM editions WHERE user_id = ? ORDER BY date DESC LIMIT 7", userID)
	found, err := collect(rows, err, func(r *sql.Rows, v *row) error { return r.Scan(&v.id, &v.e.Date, &v.e.Title) })
	if err != nil {
		return nil, err
	}
	out := make([]app.HistoryEdition, 0, len(found))
	for _, f := range found {
		rows, err := s.db.QueryContext(ctx, "SELECT topic, subject, title FROM items WHERE edition_id = ? ORDER BY position", f.id)
		if f.e.Items, err = collect(rows, err, func(r *sql.Rows, i *app.HistoryItem) error {
			return r.Scan(&i.Topic, &i.Subject, &i.Title)
		}); err != nil {
			return nil, err
		}
		out = append(out, f.e)
	}
	return out, nil
}

func (s *Store) ItemsToCheck(ctx context.Context, editionID int64) ([]app.ItemToCheck, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, title, body FROM items WHERE edition_id = ?", editionID)
	items, err := collect(rows, err, func(r *sql.Rows, it *app.ItemToCheck) error { return r.Scan(&it.ID, &it.Title, &it.Body) })
	if err != nil {
		return nil, err
	}
	for i := range items {
		rows, err := s.db.QueryContext(ctx, "SELECT id, url, quote FROM sources WHERE item_id = ?", items[i].ID)
		if items[i].Sources, err = collect(rows, err, func(r *sql.Rows, src *app.SourceToCheck) error {
			return r.Scan(&src.ID, &src.URL, &src.Quote)
		}); err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (s *Store) SaveSourceCheck(ctx context.Context, sourceID int64, status string, site, description *string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, "UPDATE sources SET status = ?, site = ?, description = ?, checked_at = ? WHERE id = ?",
		status, site, description, iso(now), sourceID)
	return err
}

func (s *Store) SaveUnsupported(ctx context.Context, itemID int64, facts []string) error {
	var v *string
	if facts != nil {
		b, _ := json.Marshal(facts)
		str := string(b)
		v = &str
	}
	_, err := s.db.ExecContext(ctx, "UPDATE items SET unsupported = ? WHERE id = ?", v, itemID)
	return err
}
