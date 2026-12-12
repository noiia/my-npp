package web

import (
	"strconv"
	"sync"
	"time"

	"newspaper/internal/domain"
)

// rateLimiter is a fixed-window counter in memory: enough for a single container. It resets on restart.
type rateLimiter struct {
	mu   sync.Mutex
	hits map[string]*window
}

type window struct {
	count int
	reset time.Time
}

func newRateLimiter() *rateLimiter { return &rateLimiter{hits: map[string]*window{}} }

func (l *rateLimiter) allow(key string, max int, period time.Duration) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.hits) > 10_000 {
		for k, w := range l.hits {
			if w.reset.Before(now) {
				delete(l.hits, k)
			}
		}
	}
	w := l.hits[key]
	if w == nil || w.reset.Before(now) {
		w = &window{reset: now.Add(period)}
		l.hits[key] = w
	}
	if w.count++; w.count > max {
		return domain.Errorf(domain.TooMany, "Too many attempts. Wait a few minutes and try again.")
	}
	return nil
}

func itoa[T int | int64](n T) string { return strconv.FormatInt(int64(n), 10) }
