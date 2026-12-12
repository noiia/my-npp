package app

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"newspaper/internal/domain"
)

type Editions struct {
	Store         EditionStore
	Alerts        *Alerts
	Fetcher       PageFetcher
	RetentionDays int
	PublicURL     string
	Background    *sync.WaitGroup

	checking sync.Mutex // source checks run one edition at a time
}

// Publish saves an edition, checks its sources in the background and alerts the reader on a new date.
func (s *Editions) Publish(ctx context.Context, u *domain.User, data []byte) (Published, bool, error) {
	now := time.Now()
	e, err := domain.ParseEdition(data, s.RetentionDays, now)
	if err != nil {
		return Published{}, false, err
	}
	saved, err := s.Store.SaveEdition(ctx, u.ID, e, s.RetentionDays, now)
	if err != nil {
		return Published{}, false, err
	}
	s.Background.Go(func() {
		s.checking.Lock()
		defer s.checking.Unlock()
		if err := s.verify(context.Background(), saved.ID); err != nil {
			slog.Error("verify failed", "err", err)
		}
	})
	if saved.Created { // a correction does not alert again
		if err := s.Alerts.Store.QueueAlert(ctx, u.ID, e.Date); err != nil {
			return Published{}, false, err
		}
		s.Background.Go(func() { s.Alerts.FlushNow(context.Background()) })
	}
	return Published{Date: e.Date, URL: s.PublicURL + "/e/" + e.Date, ExpiresAt: saved.ExpiresAt}, saved.Created, nil
}

func (s *Editions) Edition(ctx context.Context, u *domain.User, date string) (*Edition, error) {
	e, err := s.Store.Edition(ctx, u.ID, date, time.Now())
	if err == nil && e == nil {
		err = domain.Errorf(domain.NotFound, "This edition does not exist or has expired.")
	}
	return e, err
}

func (s *Editions) List(ctx context.Context, u *domain.User, q Query) ([]Summary, error) {
	if q.Date != "" && !domain.IsDate(q.Date) {
		return nil, domain.Errorf(domain.Invalid, "date must be YYYY-MM-DD")
	}
	if r := []rune(q.Q); len(r) > 200 {
		q.Q = string(r[:200])
	}
	return s.Store.ListEditions(ctx, u.ID, q, time.Now())
}

func (s *Editions) Subjects(ctx context.Context, u *domain.User) ([]string, error) {
	return s.Store.Subjects(ctx, u.ID)
}

func (s *Editions) History(ctx context.Context, u *domain.User) ([]HistoryEdition, error) {
	return s.Store.History(ctx, u.ID)
}

// verify downloads every source of an edition and records what could be confirmed.
func (s *Editions) verify(ctx context.Context, editionID int64) error {
	items, err := s.Store.ItemsToCheck(ctx, editionID)
	if err != nil {
		return err
	}
	var mu sync.Mutex
	cache := map[string]func() (string, error){}
	load := func(url string) (string, error) {
		mu.Lock()
		f, ok := cache[url]
		if !ok {
			f = sync.OnceValues(func() (string, error) { return s.Fetcher.Fetch(ctx, url) })
			cache[url] = f
		}
		mu.Unlock()
		return f()
	}

	for _, item := range items {
		var pages []string
		var wg sync.WaitGroup
		for _, src := range item.Sources {
			wg.Go(func() {
				status := domain.SourceUnreachable
				var site, description *string
				if page, err := load(src.URL); err == nil {
					text := domain.Normalize(domain.HTMLToText(page))
					mu.Lock()
					pages = append(pages, text)
					mu.Unlock()
					site, description = domain.PageMeta(page)
					switch {
					case src.Quote == "":
						status = domain.SourceNoQuote
					case strings.Contains(text, domain.Normalize(src.Quote)):
						status = domain.SourceFound
					default:
						status = domain.SourceNotFound
					}
				}
				if err := s.Store.SaveSourceCheck(ctx, src.ID, status, site, description, time.Now()); err != nil {
					slog.Error("saving source check failed", "err", err)
				}
			})
		}
		wg.Wait()
		var unsupported []string // stays nil when no page could be read
		if len(pages) > 0 {
			unsupported = []string{}
			for _, f := range domain.ExtractFacts(item.Title + "\n" + item.Body) {
				if !slices.ContainsFunc(pages, func(p string) bool { return domain.ContainsFact(p, f) }) {
					unsupported = append(unsupported, f)
				}
			}
		}
		if err := s.Store.SaveUnsupported(ctx, item.ID, unsupported); err != nil {
			return err
		}
	}
	return nil
}
