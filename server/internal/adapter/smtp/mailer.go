// Package smtp sends mail through the configured SMTP server.
package smtp

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/wneessen/go-mail"

	"newspaper/internal/app"
)

type Config struct {
	Host, Security, User, Pass, From, FromName string
	Port                                       int
}

// ConfigFromEnv returns nil when SMTP_HOST is unset (email is optional), and an error on a half-filled setup.
func ConfigFromEnv(env func(string) string) (*Config, error) {
	host := strings.TrimSpace(env("SMTP_HOST"))
	if host == "" {
		return nil, nil
	}
	c := Config{Host: host, Security: env("SMTP_SECURITY"), User: strings.TrimSpace(env("SMTP_USER")), Pass: env("SMTP_PASS")}
	if c.Security == "" {
		c.Security = "starttls"
	}
	if c.Security != "starttls" && c.Security != "tls" && c.Security != "none" {
		return nil, errors.New("SMTP_SECURITY must be starttls, tls or none")
	}
	c.Port = 587
	if c.Security == "tls" {
		c.Port = 465
	}
	if p := env("SMTP_PORT"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return nil, errors.New("SMTP_PORT must be a port number")
		}
		c.Port = n
	}
	if (c.User == "") != (c.Pass == "") {
		return nil, errors.New("set both SMTP_USER and SMTP_PASS, or neither")
	}
	if c.From = strings.TrimSpace(env("MAIL_FROM")); c.From == "" {
		c.From = c.User
	}
	if !strings.Contains(c.From, "@") {
		return nil, errors.New("MAIL_FROM must be an email address")
	}
	if c.FromName = strings.TrimSpace(env("MAIL_FROM_NAME")); c.FromName == "" {
		c.FromName = "Morning Edition"
	}
	return &c, nil
}

type Mailer struct{ c Config }

func New(c Config) *Mailer { return &Mailer{c} }

func (m *Mailer) Send(ctx context.Context, to string, content app.Mail) error {
	opts := []mail.Option{mail.WithPort(m.c.Port), mail.WithTimeout(20 * time.Second)}
	switch m.c.Security {
	case "tls":
		opts = append(opts, mail.WithSSL())
	case "starttls":
		opts = append(opts, mail.WithTLSPolicy(mail.TLSMandatory)) // never fall back to sending the password in clear text
	default:
		opts = append(opts, mail.WithTLSPolicy(mail.NoTLS))
	}
	if m.c.User != "" {
		auth := mail.SMTPAuthAutoDiscover
		if m.c.Security == "none" {
			auth = mail.SMTPAuthPlainNoEnc // trusted local relay only, as documented
		}
		opts = append(opts, mail.WithSMTPAuth(auth), mail.WithUsername(m.c.User), mail.WithPassword(m.c.Pass))
	}
	client, err := mail.NewClient(m.c.Host, opts...)
	if err != nil {
		return err
	}
	msg := mail.NewMsg()
	if err := msg.FromFormat(m.c.FromName, m.c.From); err != nil {
		return err
	}
	if err := msg.To(to); err != nil {
		return err
	}
	msg.Subject(content.Subject)
	msg.SetBodyString(mail.TypeTextPlain, content.Text)
	msg.AddAlternativeString(mail.TypeTextHTML, content.HTML)
	return client.DialAndSendWithContext(ctx, msg)
}
