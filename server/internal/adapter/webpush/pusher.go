// Package webpush sends browser push notifications with VAPID keys.
package webpush

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	wp "github.com/SherClockHolmes/webpush-go"

	"newspaper/internal/app"
)

type Keys struct {
	PublicKey  string `json:"publicKey"`
	PrivateKey string `json:"privateKey"`
}

// GenerateKeys returns a new key pair as JSON, the form it is stored in.
func GenerateKeys() (string, error) {
	private, public, err := wp.GenerateVAPIDKeys()
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(Keys{PublicKey: public, PrivateKey: private})
	return string(b), err
}

type Pusher struct {
	keys    Keys
	subject string
	client  *http.Client
}

func New(keysJSON, subject string) (*Pusher, error) {
	var k Keys
	if err := json.Unmarshal([]byte(keysJSON), &k); err != nil {
		return nil, fmt.Errorf("stored VAPID keys: %w", err)
	}
	// The library adds "mailto:" itself.
	return &Pusher{keys: k, subject: strings.TrimPrefix(subject, "mailto:"), client: &http.Client{Timeout: 10 * time.Second}}, nil
}

func (p *Pusher) PublicKey() string { return p.keys.PublicKey }

func (p *Pusher) Push(ctx context.Context, s app.Subscription, payload []byte) error {
	res, err := wp.SendNotificationWithContext(ctx, payload, &wp.Subscription{
		Endpoint: s.Endpoint, Keys: wp.Keys{P256dh: s.Keys.P256dh, Auth: s.Keys.Auth},
	}, &wp.Options{
		HTTPClient: p.client, Subscriber: p.subject, VAPIDPublicKey: p.keys.PublicKey, VAPIDPrivateKey: p.keys.PrivateKey,
		TTL: 12 * 3600, Urgency: wp.UrgencyNormal,
	})
	if err != nil {
		return err
	}
	res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return app.ErrGone
	case res.StatusCode >= 300:
		return fmt.Errorf("push service answered %d", res.StatusCode)
	}
	return nil
}
