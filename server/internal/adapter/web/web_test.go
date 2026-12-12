package web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"newspaper/internal/adapter/fetch"
	"newspaper/internal/adapter/smtp"
	"newspaper/internal/adapter/sqlite"
	"newspaper/internal/adapter/web"
	"newspaper/internal/app"
	"newspaper/internal/domain"
	"newspaper/internal/security"
)

const (
	secret   = "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
	password = "correct horse battery"
)

type sent struct {
	to string
	app.Mail
}

type fakes struct {
	mu     sync.Mutex
	mails  []sent
	pushed []string
}

func (f *fakes) Send(_ context.Context, to string, m app.Mail) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mails = append(f.mails, sent{to, m})
	return nil
}

func (f *fakes) Push(_ context.Context, _ app.Subscription, payload []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pushed = append(f.pushed, string(payload))
	return nil
}

func (f *fakes) Fetch(context.Context, string) (string, error) {
	return `<meta property="og:site_name" content="Docker"><p>Fixed in "<code>29.1.2</code>" today.</p>`, nil
}

func (f *fakes) counts() (mails, pushed int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.mails), len(f.pushed)
}

type env struct {
	t      *testing.T
	store  *sqlite.Store
	srv    *httptest.Server
	f      *fakes
	alerts *app.Alerts
	bg     *sync.WaitGroup
}

type response struct {
	status int
	body   any
	cookie string
}

func (r response) obj() map[string]any { m, _ := r.body.(map[string]any); return m }

func start(t *testing.T, withMail bool) *env {
	store, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakes{}
	var mailer app.Mailer
	if withMail {
		mailer = f
	}
	bg := &sync.WaitGroup{}
	alerts := &app.Alerts{Store: store, Pusher: f, Mail: mailer, PublicURL: "https://news.test"}
	e := web.New(&web.Server{
		Accounts: &app.Accounts{Store: store, Mail: mailer, PublicURL: "https://news.test", AllowedDomains: []string{"example.org"},
			JWTSecret: secret, Background: bg},
		Editions: &app.Editions{Store: store, Alerts: alerts, Fetcher: f, RetentionDays: 90, PublicURL: "https://news.test", Background: bg},
		Alerts:   alerts, PublicDir: t.TempDir(), SecureCookies: true,
	})
	srv := httptest.NewServer(e)
	t.Cleanup(func() { srv.Close(); bg.Wait(); store.Close() })
	return &env{t, store, srv, f, alerts, bg}
}

type opts struct {
	body          any
	token, cookie string
}

func (e *env) call(path string, o opts) response {
	e.t.Helper()
	method, body := http.MethodGet, []byte(nil)
	if o.body != nil {
		method = http.MethodPost
		body, _ = json.Marshal(o.body)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, bytes.NewReader(body))
	if o.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if o.token != "" {
		req.Header.Set("Authorization", "Bearer "+o.token)
	}
	if o.cookie != "" {
		req.Header.Set("Cookie", o.cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var r response
	r.status, r.cookie = res.StatusCode, res.Header.Get("Set-Cookie")
	_ = json.NewDecoder(res.Body).Decode(&r.body)
	return r
}

func (e *env) count(table string) int {
	var n int
	if err := e.store.DB().QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

type account struct {
	id                 int64
	cookie, api, token string
}

// account creates a ready account with a session and a publishing token.
func (e *env) account(username, email string) account {
	e.t.Helper()
	hash, _ := security.HashPassword(password)
	salt := security.RandomSalt()
	id, err := e.store.InsertUser(context.Background(), app.NewUser{Username: username, Email: email, PasswordHash: hash,
		EndpointSalt: salt, EndpointKey: security.EndpointKey(username, salt), Policy: domain.DefaultPolicy()})
	if err != nil {
		e.t.Fatal(err)
	}
	login := e.call("/api/auth/login", opts{body: map[string]string{"email": email, "password": password}})
	cookie, _, _ := strings.Cut(login.cookie, ";")
	u, _ := url.Parse(login.obj()["endpoint"].(string))
	token := e.call("/api/me/token", opts{body: map[string]string{"password": password}, cookie: cookie}).obj()["token"].(string)
	return account{id, cookie, u.Path, token}
}

func day(offset int) string { return time.Now().AddDate(0, 0, offset).UTC().Format(time.DateOnly) }

func edition(date, body string, extra map[string]any) map[string]any {
	e := map[string]any{"date": date, "title": "Edition " + date, "items": []any{map[string]any{
		"topic": "docker-engine", "section": "security", "subject": "Docker", "title": "Engine update", "body": body, "severity": "high",
		"sources": []any{map[string]any{"url": "https://example.com/a", "title": "Notes", "quote": "Fixed in “29.1.2” today."}},
	}}}
	for k, v := range extra {
		e[k] = v
	}
	return e
}

func expect(t *testing.T, label string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %d, want %d", label, got, want)
	}
}

func TestSignup(t *testing.T) {
	e := start(t, true)
	signup := func(email, username string) int {
		return e.call("/api/auth/signup", opts{body: map[string]string{"username": username, "email": email, "password": password}}).status
	}
	expect(t, "other domain", signup("sam@other.org", "Sam"), 403)
	expect(t, "subdomain", signup("sam@sub.example.org", "Sam"), 403)
	expect(t, "allowed", signup("Sam@Example.org", "Sam"), 202)
	e.bg.Wait()
	if len(e.f.mails) != 1 || e.f.mails[0].to != "sam@example.org" || regexp.MustCompile(`Sam\b`).MatchString(e.f.mails[0].Text) {
		t.Fatalf("confirmation mail: %+v", e.f.mails)
	}
	token := regexp.MustCompile(`confirm#(\S+)`).FindStringSubmatch(e.f.mails[0].Text)[1]
	expect(t, "login before confirming", e.call("/api/auth/login", opts{body: map[string]string{"email": "sam@example.org", "password": password}}).status, 401)
	expect(t, "wrong password", e.call("/api/auth/confirm", opts{body: map[string]string{"token": token, "password": "not the password"}}).status, 400)
	confirmed := e.call("/api/auth/confirm", opts{body: map[string]string{"token": token, "password": password}})
	expect(t, "confirm", confirmed.status, 200)
	if !regexp.MustCompile(`Max-Age=\d+; HttpOnly; Secure; SameSite=Lax`).MatchString(confirmed.cookie) {
		t.Errorf("cookie %q", confirmed.cookie)
	}
	expect(t, "reused link", e.call("/api/auth/confirm", opts{body: map[string]string{"token": token, "password": password}}).status, 400)
	expect(t, "same email again", signup("sam@example.org", "Impostor"), 202) // same answer, no second account
	e.bg.Wait()
	expect(t, "mails", len(e.f.mails), 1)
	expect(t, "users", e.count("users"), 1)
}

func TestSignupClosedWithoutMail(t *testing.T) {
	e := start(t, false)
	res := e.call("/api/auth/signup", opts{body: map[string]string{"username": "a", "email": "a@example.org", "password": password}})
	expect(t, "signup", res.status, 403)
}

func TestUsersOnlySeeTheirOwnNewspaper(t *testing.T) {
	e := start(t, true)
	a := e.account("noia", "a@example.org")
	b := e.account("noia", "b@example.org") // same username is fine
	if a.api == b.api {
		t.Fatal("same address")
	}
	expect(t, "publish", e.call(a.api+"/editions", opts{body: edition(day(0), "Secret of A, release 29.1.2.", nil), token: a.token}).status, 201)
	expect(t, "B token on A", e.call(a.api+"/editions", opts{body: edition(day(0), "x", nil), token: b.token}).status, 401)
	expect(t, "A token on B", e.call(b.api+"/editions", opts{body: edition(day(0), "x", nil), token: a.token}).status, 401)
	expect(t, "history with B token", e.call(a.api+"/history", opts{token: b.token}).status, 401)
	expect(t, "history with cookie", e.call(a.api+"/history", opts{cookie: a.cookie}).status, 401)
	expect(t, "B edition", e.call(b.api+"/editions/"+day(0), opts{token: b.token}).status, 404)
	for _, path := range []string{"/api/editions", "/api/editions?q=secret", "/api/subjects"} {
		expect(t, path+" signed out", e.call(path, opts{}).status, 401)
		if got := e.call(path, opts{cookie: b.cookie}).body.([]any); len(got) != 0 {
			t.Errorf("%s: B sees %v", path, got)
		}
	}
	expect(t, "B reads A's date", e.call("/api/editions/"+day(0), opts{cookie: b.cookie}).status, 404)
	expect(t, "prefix search", len(e.call("/api/editions?q=secr", opts{cookie: a.cookie}).body.([]any)), 1)

	// Publishing the same date for B does not touch A's edition.
	e.call(b.api+"/editions", opts{body: edition(day(0), "B text.", nil), token: b.token})
	e.bg.Wait()
	mine := e.call("/api/editions/"+day(0), opts{cookie: a.cookie}).obj()
	it := mine["items"].([]any)[0].(map[string]any)
	src := it["sources"].([]any)[0].(map[string]any)
	if !strings.Contains(it["body"].(string), "Secret of A") || src["status"] != "found" || src["site"] != "Docker" || it["previous"] != nil {
		t.Errorf("edition %v", mine)
	}
	if u := it["unsupported"].([]any); len(u) != 0 {
		t.Errorf("unsupported %v", u)
	}
}

func TestTokensAreReplacedRevokedAndNeverForged(t *testing.T) {
	e := start(t, true)
	a := e.account("a", "a@example.org")
	history := func(token string) int { return e.call(a.api+"/history", opts{token: token}).status }
	expect(t, "valid", history(a.token), 200)
	other, _ := security.SignToken(strings.Repeat("y", 40), a.id, 1, 1)
	expect(t, "other secret", history(other), 401)
	expired, _ := security.SignToken(secret, a.id, 1, -1)
	expect(t, "expired", history(expired), 401)
	expect(t, "wrong password", e.call("/api/me/token", opts{body: map[string]string{"password": "wrong password!"}, cookie: a.cookie}).status, 403)
	next := e.call("/api/me/token", opts{body: map[string]string{"password": password}, cookie: a.cookie}).obj()["token"].(string)
	expect(t, "replaced", history(a.token), 401)
	expect(t, "new", history(next), 200)

	e.call("/api/auth/logout", opts{body: map[string]any{}, cookie: a.cookie})
	expect(t, "after logout", e.call("/api/me", opts{cookie: a.cookie}).status, 401)
}

func TestDeletingAnAccountRemovesEverything(t *testing.T) {
	e := start(t, true)
	a := e.account("a", "a@example.org")
	e.call(a.api+"/editions", opts{body: edition(day(0), "Text.", nil), token: a.token})
	e.bg.Wait()
	expect(t, "delete", e.call("/api/me/delete", opts{body: map[string]string{"password": password}, cookie: a.cookie}).status, 200)
	for _, table := range []string{"users", "sessions", "editions", "items", "sources", "items_fts"} {
		expect(t, table, e.count(table), 0)
	}
}

func TestLoginAttemptsAreLimited(t *testing.T) {
	e := start(t, true)
	var last []int
	for range 10 {
		last = append(last, e.call("/api/auth/login", opts{body: map[string]string{"email": "z@example.org", "password": "nope nope nope"}}).status)
	}
	expect(t, "9th", last[8], 429)
	expect(t, "10th", last[9], 429)
}

func TestNotificationPolicy(t *testing.T) {
	e := start(t, true)
	a := e.account("a", "a@example.org")
	if _, err := e.store.DB().Exec("INSERT INTO subscriptions VALUES ('https://fcm.googleapis.com/x', ?, 'a', 'b', 'now')", a.id); err != nil {
		t.Fatal(err)
	}
	setPolicy := func(change map[string]any) int {
		p := map[string]any{"push": true, "email": false, "subjects": []string{}, "minSeverity": nil, "quietStart": nil, "quietEnd": nil, "timezone": "Europe/Paris"}
		for k, v := range change {
			p[k] = v
		}
		return e.call("/api/me/policy", opts{body: p, cookie: a.cookie}).status
	}
	publish := func(date string) {
		e.call(a.api+"/editions", opts{body: edition(date, "Text.", nil), token: a.token})
		e.bg.Wait()
	}

	expect(t, "policy", setPolicy(map[string]any{"subjects": []string{"Odoo"}}), 200)
	publish(day(-4))
	setPolicy(map[string]any{"minSeverity": "critical"})
	publish(day(-3))
	mails, pushed := e.f.counts()
	expect(t, "nothing matched", mails+pushed, 0)

	setPolicy(map[string]any{"email": true, "subjects": []string{"docker"}, "minSeverity": "medium"})
	publish(day(-2))
	publish(day(-2)) // a correction does not alert again
	mails, pushed = e.f.counts()
	expect(t, "pushed", pushed, 1)
	expect(t, "mailed", mails, 1)

	// Quiet all day except one minute: the alert waits, then leaves once.
	setPolicy(map[string]any{"quietStart": "00:00", "quietEnd": "23:59", "timezone": "UTC"})
	if time.Now().UTC().Format("15:04") != "23:59" {
		publish(day(-1))
		_, pushed = e.f.counts()
		expect(t, "held", pushed, 1)
		later, _ := time.Parse(time.RFC3339, day(1)+"T23:59:00Z")
		_ = e.alerts.Flush(context.Background(), later)
		_ = e.alerts.Flush(context.Background(), later)
		_, pushed = e.f.counts()
		expect(t, "released once", pushed, 2)
	}
	expect(t, "bad policy", setPolicy(map[string]any{"subjects": "Go"}), 400)
}

func TestRetentionRemovesExpiredEditions(t *testing.T) {
	e := start(t, true)
	a := e.account("a", "a@example.org")
	e.call(a.api+"/editions", opts{body: edition(day(0), "Short lived.", map[string]any{"retention_days": 1}), token: a.token})
	e.bg.Wait()
	ctx := context.Background()
	if n, _ := e.store.PurgeEditions(ctx, time.Now()); n != 0 {
		t.Error("purged too early")
	}
	if n, _ := e.store.PurgeEditions(ctx, time.Now().Add(48*time.Hour)); n != 1 {
		t.Error("not purged")
	}
	expect(t, "fts", e.count("items_fts"), 0)
}

func TestIDsAreNeverReused(t *testing.T) {
	e := start(t, true)
	a := e.account("a", "a@example.org")
	ids := func() (item, source int) {
		e.call(a.api+"/editions", opts{body: edition(day(0), "Text.", nil), token: a.token})
		e.bg.Wait()
		_ = e.store.DB().QueryRow("SELECT i.id, s.id FROM items i JOIN sources s ON s.item_id = i.id").Scan(&item, &source)
		return
	}
	i1, s1 := ids()
	i2, s2 := ids()
	if i2 <= i1 || s2 <= s1 {
		t.Error("ids reused")
	}
}

func TestPathsTheProxyCouldReadDifferentlyAreRefused(t *testing.T) {
	e := start(t, true)
	for _, path := range []string{`/api/publish/..\editions`, "/api/publish/%2e%2e/editions", "/api/publish/../editions"} {
		req, _ := http.NewRequest(http.MethodGet, e.srv.URL, nil)
		req.URL.Opaque = path // sent as is, not cleaned by the client
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		expect(t, path, res.StatusCode, 400)
	}
}

func TestBodiesMustBeJSON(t *testing.T) {
	e := start(t, true)
	res, _ := http.Post(e.srv.URL+"/api/auth/login", "text/plain", strings.NewReader("{}"))
	res.Body.Close()
	expect(t, "content type", res.StatusCode, 415)
	res, _ = http.Post(e.srv.URL+"/api/auth/login", "application/json", strings.NewReader(strings.Repeat(" ", 5000)))
	res.Body.Close()
	expect(t, "size", res.StatusCode, 413)
}

func TestOutboundRequestsOnlyGoWhereTheyShould(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "192.168.2.200", "100.100.0.1", "169.254.169.254", "::1", "fd00::1", "::ffff:10.0.0.1", "2002::1"} {
		if fetch.IsPublicAddress(ip) {
			t.Errorf("%s is public", ip)
		}
	}
	if !fetch.IsPublicAddress("93.184.216.34") || !fetch.IsPublicAddress("2606:4700::1") {
		t.Error("public address refused")
	}
	if !app.IsPushEndpoint("https://web.push.apple.com/abc") {
		t.Error("apple refused")
	}
	for _, u := range []string{"https://192.168.1.1/", "https://fcm.googleapis.com.evil.test/", "http://fcm.googleapis.com/", "https://fcm.googleapis.com:8443/"} {
		if app.IsPushEndpoint(u) {
			t.Errorf("%s accepted", u)
		}
	}
	_, err := fetch.New().Fetch(context.Background(), "http://127.0.0.1:1/")
	if err == nil || !strings.Contains(err.Error(), "not a public address") {
		t.Errorf("fetched a private address: %v", err)
	}
}

func TestHalfAnSMTPSetupIsRefused(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if c, err := smtp.ConfigFromEnv(env(nil)); c != nil || err != nil {
		t.Error("no host should mean no mail")
	}
	if _, err := smtp.ConfigFromEnv(env(map[string]string{"SMTP_HOST": "smtp.test", "SMTP_USER": "a@b.c"})); err == nil || !strings.Contains(err.Error(), "SMTP_PASS") {
		t.Error(err)
	}
	c, err := smtp.ConfigFromEnv(env(map[string]string{"SMTP_HOST": "smtp.test", "SMTP_SECURITY": "tls", "SMTP_USER": "a@b.c", "SMTP_PASS": "pw"}))
	if err != nil || c.Port != 465 || c.From != "a@b.c" || c.FromName != "Morning Edition" {
		t.Error(c, err)
	}
}
