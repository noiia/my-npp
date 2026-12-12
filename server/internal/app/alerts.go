package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"newspaper/internal/domain"
)

type Alerts struct {
	Store     AlertStore
	Pusher    Pusher
	Mail      Mailer // nil without SMTP
	PublicURL string
}

type pushMessage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

// FlushNow sends what is waiting and logs failures; for background use.
func (a *Alerts) FlushNow(ctx context.Context) {
	if err := a.Flush(ctx, time.Now()); err != nil {
		slog.Error("alerts failed", "err", err)
	}
}

// Flush sends what is waiting, except to people currently in their quiet hours.
func (a *Alerts) Flush(ctx context.Context, now time.Time) error {
	waiting, err := a.Store.PendingAlerts(ctx)
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	for _, p := range waiting {
		if p.EditionID != nil && p.Policy.IsQuiet(now) {
			continue
		}
		// Claimed before sending, so two flushes never send twice.
		claimed, err := a.Store.ClaimAlert(ctx, p.UserID, p.Date)
		if err != nil {
			return err
		}
		if !claimed || p.EditionID == nil {
			continue
		}
		all, err := a.Store.Headlines(ctx, *p.EditionID)
		if err != nil {
			return err
		}
		items := p.Policy.Matching(all)
		if len(items) == 0 {
			continue
		}
		path := "/e/" + p.Date
		if p.Policy.Push {
			titles := make([]string, 0, 3)
			for _, i := range items[:min(3, len(items))] {
				titles = append(titles, i.Title)
			}
			msg := pushMessage{Title: p.Title, Body: strings.Join(titles, "\n"), URL: path}
			wg.Go(func() { a.PushTo(ctx, p.UserID, msg, "") })
		}
		if p.Policy.Email && a.Mail != nil {
			wg.Go(func() {
				if err := a.Mail.Send(ctx, p.Email, editionMail(p.Title, items, a.PublicURL+path)); err != nil {
					slog.Error("mail failed", "err", err)
				}
			})
		}
	}
	wg.Wait()
	return nil
}

// PushTo sends to every device of one user (or only to one of them), forgetting those the push service
// reports as gone. It returns how many accepted the message.
func (a *Alerts) PushTo(ctx context.Context, userID int64, msg pushMessage, only string) int {
	subs, err := a.Store.SubscriptionsOf(ctx, userID)
	if err != nil {
		slog.Error("push failed", "err", err)
		return 0
	}
	payload, _ := json.Marshal(msg)
	var delivered atomic.Int32
	var wg sync.WaitGroup
	for _, s := range subs {
		if only != "" && s.Endpoint != only {
			continue
		}
		wg.Go(func() {
			err := a.Pusher.Push(ctx, s, payload)
			switch {
			case err == nil:
				delivered.Add(1)
			case errors.Is(err, ErrGone):
				_ = a.Store.RemoveSubscription(ctx, userID, s.Endpoint)
			default:
				slog.Error("push failed", "err", err)
			}
		})
	}
	wg.Wait()
	return int(delivered.Load())
}

// The server posts to whatever address a browser registers, so only real push services are accepted.
var pushHost = regexp.MustCompile(`^fcm\.googleapis\.com$|\.push\.services\.mozilla\.com$|\.push\.apple\.com$|\.notify\.windows\.com$`)

func IsPushEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Port() == "" && u.User == nil && pushHost.MatchString(u.Hostname())
}

func (a *Alerts) Subscribe(ctx context.Context, u *domain.User, s Subscription) error {
	ok := true
	for _, v := range []string{s.Endpoint, s.Keys.P256dh, s.Keys.Auth} {
		ok = ok && v != "" && len(v) < 1000
	}
	if !ok || !IsPushEndpoint(s.Endpoint) {
		return domain.Errorf(domain.Invalid, "This browser uses an unknown push service.")
	}
	return a.Store.SaveSubscription(ctx, u.ID, s, time.Now())
}

func (a *Alerts) Unsubscribe(ctx context.Context, u *domain.User, endpoint string) error {
	return a.Store.RemoveSubscription(ctx, u.ID, endpoint)
}

func (a *Alerts) TestPush(ctx context.Context, u *domain.User, endpoint string) error {
	if endpoint == "" {
		return domain.Errorf(domain.Invalid, "endpoint is required")
	}
	msg := pushMessage{Title: "Notifications are on", Body: "You will be told when a new edition arrives.", URL: "/"}
	if a.PushTo(ctx, u.ID, msg, endpoint) == 0 {
		return domain.Errorf(domain.Unavailable, "The push service did not accept the message.")
	}
	return nil
}
