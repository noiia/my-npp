// Command newspaper runs the Morning Edition server, and its administrator commands.
//
//	newspaper                 serve
//	newspaper health          exit 0 if the local server answers
//	newspaper user ...        list | add <email> <username> | password <email> | delete <email>
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"text/tabwriter"
	"time"
	_ "time/tzdata" // quiet hours need time zones, and the runtime image has none

	"newspaper/internal/adapter/fetch"
	"newspaper/internal/adapter/smtp"
	"newspaper/internal/adapter/sqlite"
	"newspaper/internal/adapter/web"
	"newspaper/internal/adapter/webpush"
	"newspaper/internal/app"
	"newspaper/internal/domain"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func domains() []string {
	var out []string
	for _, d := range strings.Split(os.Getenv("ALLOWED_EMAIL_DOMAINS"), ",") {
		if d = strings.ToLower(strings.TrimSpace(d)); d != "" {
			out = append(out, d)
		}
	}
	return out
}

func run(args []string) error {
	command := "serve"
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	port := env("PORT", "8080")
	switch command {
	case "health":
		res, err := http.Get("http://127.0.0.1:" + port + "/healthz")
		if err != nil || res.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return nil
	case "user":
		return userCommand(args)
	case "serve":
		return serve(port)
	}
	return fmt.Errorf("unknown command %q: serve, health or user", command)
}

func userCommand(args []string) error {
	store, err := sqlite.Open(env("DB_PATH", "./newspaper.db"))
	if err != nil {
		return err
	}
	defer store.Close()
	ctx := context.Background()
	accounts := &app.Accounts{Store: store, AllowedDomains: domains(), Background: &sync.WaitGroup{}}
	usage := errors.New("usage: user list | add <email> <username> | password <email> | delete <email>")
	if len(args) == 0 {
		return usage
	}
	if args[0] == "list" {
		users, err := store.ListUsers(ctx)
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tUSERNAME\tEMAIL\tCREATED")
		for _, u := range users {
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\n", u.ID, u.Username, u.Email, u.CreatedAt)
		}
		return w.Flush()
	}
	if len(args) < 2 {
		return usage
	}
	if args[0] == "add" {
		password, err := accounts.CreateUser(ctx, strings.Join(args[2:], " "), args[1])
		if err != nil {
			return err
		}
		fmt.Println("Account created. Password (shown once):", password)
		return nil
	}
	email, err := domain.CleanEmail(args[1])
	if err != nil {
		return err
	}
	u, err := store.UserByEmail(ctx, email)
	if err != nil {
		return err
	}
	if u == nil {
		return errors.New("no account with this email")
	}
	switch args[0] {
	case "password":
		password, err := accounts.ResetPassword(ctx, u.ID)
		if err != nil {
			return err
		}
		fmt.Println("New password (shown once):", password)
	case "delete":
		if err := store.DeleteUser(ctx, u.ID); err != nil {
			return err
		}
		fmt.Println("Account and its editions deleted.")
	default:
		return usage
	}
	return nil
}

func serve(port string) error {
	jwtSecret := os.Getenv("JWT_SECRET")
	if len(jwtSecret) < 32 {
		return errors.New("JWT_SECRET must be set and at least 32 characters (openssl rand -hex 32)")
	}
	retention, err := strconv.Atoi(env("RETENTION_DAYS", "90"))
	if err != nil || retention < 1 {
		return errors.New("RETENTION_DAYS must be a positive integer")
	}
	allowed := domains()
	if len(allowed) == 0 {
		return errors.New("ALLOWED_EMAIL_DOMAINS must list domains (or * for any)")
	}
	publicURL := strings.TrimSuffix(os.Getenv("PUBLIC_URL"), "/")
	if !strings.HasPrefix(publicURL, "http://") && !strings.HasPrefix(publicURL, "https://") {
		return errors.New("PUBLIC_URL must be the address of the app, e.g. https://news.example.org")
	}
	smtpConfig, err := smtp.ConfigFromEnv(os.Getenv)
	if err != nil {
		return err
	}
	var mailer app.Mailer
	if smtpConfig != nil {
		mailer = smtp.New(*smtpConfig)
	}

	store, err := sqlite.Open(env("DB_PATH", "./newspaper.db"))
	if err != nil {
		return err
	}
	defer store.Close()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	// Push keys are generated on first start and kept in the database.
	keys, err := store.Setting(ctx, "vapid", webpush.GenerateKeys)
	if err != nil {
		return err
	}
	pusher, err := webpush.New(keys, env("VAPID_SUBJECT", "mailto:admin@example.com"))
	if err != nil {
		return err
	}

	var background sync.WaitGroup
	alerts := &app.Alerts{Store: store, Pusher: pusher, Mail: mailer, PublicURL: publicURL}
	editions := &app.Editions{Store: store, Alerts: alerts, Fetcher: fetch.New(), RetentionDays: retention,
		PublicURL: publicURL, Background: &background}
	accounts := &app.Accounts{Store: store, Mail: mailer, PublicURL: publicURL, AllowedDomains: allowed,
		JWTSecret: jwtSecret, Background: &background}

	purge := func() {
		now := time.Now()
		if n, err := store.PurgeEditions(ctx, now); err != nil {
			slog.Error("purge failed", "err", err)
		} else if n > 0 {
			slog.Info("purged expired editions", "count", n)
		}
		if err := store.PurgeAuth(ctx, now); err != nil {
			slog.Error("purge failed", "err", err)
		}
	}
	purge()
	background.Go(func() {
		hourly, minutely := time.NewTicker(time.Hour), time.NewTicker(time.Minute)
		defer hourly.Stop()
		defer minutely.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-hourly.C:
				purge()
			case <-minutely.C:
				alerts.FlushNow(ctx) // delivers alerts held back by quiet hours
			}
		}
	})

	e := web.New(&web.Server{Accounts: accounts, Editions: editions, Alerts: alerts, VAPIDPublicKey: pusher.PublicKey(),
		PublicDir: env("PUBLIC_DIR", "./public"), SecureCookies: strings.HasPrefix(publicURL, "https://")})
	srv := &http.Server{Addr: ":" + port, Handler: e, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: time.Minute}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("newspaper listening", "port", port)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err = srv.Shutdown(shutdown)
	background.Wait() // let source checks and mail in flight finish before the database closes
	return err
}
