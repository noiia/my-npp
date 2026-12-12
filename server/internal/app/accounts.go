package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"newspaper/internal/domain"
	"newspaper/internal/security"
)

const (
	SessionDays = 30
	TokenDays   = 180
	day         = 24 * time.Hour
)

type Accounts struct {
	Store          UserStore
	Mail           Mailer // nil without SMTP: no self-signup, no email
	PublicURL      string
	AllowedDomains []string
	JWTSecret      string
	Background     *sync.WaitGroup // tracks mail sent after the answer
}

func (a *Accounts) Profile(u *domain.User) Profile {
	return Profile{Username: u.Username, Email: u.Email, Policy: u.Policy, EmailAvailable: a.Mail != nil,
		Endpoint: a.PublicURL + "/api/publish/" + u.EndpointKey}
}

func (a *Accounts) newUser(username, email, hash string) NewUser {
	salt := security.RandomSalt()
	return NewUser{Username: username, Email: email, PasswordHash: hash, EndpointSalt: salt,
		EndpointKey: security.EndpointKey(username, salt), Policy: domain.DefaultPolicy()}
}

// CreateUser is for administrators: no confirmation, a generated password.
func (a *Accounts) CreateUser(ctx context.Context, username, email string) (password string, err error) {
	if username, err = domain.CleanUsername(username); err != nil {
		return "", err
	}
	if email, err = domain.CleanEmail(email); err != nil {
		return "", err
	}
	if u, err := a.Store.UserByEmail(ctx, email); err != nil || u != nil {
		return "", orError(err, domain.Errorf(domain.Conflict, "this email already has an account"))
	}
	if !domain.DomainAllowed(email, a.AllowedDomains) {
		return "", domain.Errorf(domain.Forbidden, "email domain is not in ALLOWED_EMAIL_DOMAINS")
	}
	password = security.RandomToken()[:20]
	hash, err := security.HashPassword(password)
	if err != nil {
		return "", err
	}
	_, err = a.Store.InsertUser(ctx, a.newUser(username, email, hash))
	return password, err
}

func (a *Accounts) ResetPassword(ctx context.Context, userID int64) (string, error) {
	password := security.RandomToken()[:20]
	hash, err := security.HashPassword(password)
	if err != nil {
		return "", err
	}
	return password, a.Store.SetPassword(ctx, userID, hash)
}

func orError(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

// Signup stores a signup awaiting confirmation and mails the link. The answer is the same whether or
// not the address already has an account.
func (a *Accounts) Signup(ctx context.Context, username, email, password string) error {
	if a.Mail == nil {
		return domain.Errorf(domain.Forbidden, "Signup is closed. Ask the administrator for an account.")
	}
	var err error
	if username, err = domain.CleanUsername(username); err != nil {
		return err
	}
	if email, err = domain.CleanEmail(email); err != nil {
		return err
	}
	if password, err = domain.CleanPassword(password); err != nil {
		return err
	}
	if !domain.DomainAllowed(email, a.AllowedDomains) {
		return domain.Errorf(domain.Forbidden, "This email domain cannot register here.")
	}
	hash, err := security.HashPassword(password) // always hashed, so timing does not reveal accounts
	if err != nil {
		return err
	}
	if u, err := a.Store.UserByEmail(ctx, email); err != nil || u != nil {
		return err
	}
	token := security.RandomToken()
	if err := a.Store.SaveSignup(ctx, Signup{Email: email, Username: username, PasswordHash: hash,
		TokenHash: security.SHA256(token), ExpiresAt: time.Now().Add(day)}); err != nil {
		return err
	}
	// The token travels after "#" so it stays out of server logs.
	a.sendLater(email, confirmMail(a.PublicURL+"/confirm#"+token))
	return nil
}

func (a *Accounts) sendLater(to string, m Mail) {
	a.Background.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := a.Mail.Send(ctx, to, m); err != nil {
			slog.Error("mail failed", "err", err)
		}
	})
}

// Confirm asks for the password again, so a signup made with someone else's address cannot be confirmed by them.
func (a *Accounts) Confirm(ctx context.Context, token, password string) (*domain.User, string, error) {
	hash := security.SHA256(token)
	s, err := a.Store.SignupByToken(ctx, hash, time.Now())
	if err != nil {
		return nil, "", err
	}
	if s == nil || !security.CheckPassword(password, s.PasswordHash) {
		return nil, "", domain.Errorf(domain.Invalid, "This link has expired or the password does not match. Sign up again if needed.")
	}
	id, ok, err := a.Store.CompleteSignup(ctx, hash, a.newUser(s.Username, s.Email, s.PasswordHash))
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", domain.Errorf(domain.Invalid, "This link has already been used.")
	}
	return a.signIn(ctx, id)
}

// Compared against when the email is unknown, so both cases take the same time.
var decoy = sync.OnceValue(func() string { h, _ := security.HashPassword(security.RandomToken()); return h })

func (a *Accounts) Login(ctx context.Context, email, password string) (*domain.User, string, error) {
	email, err := domain.CleanEmail(email)
	if err != nil {
		return nil, "", err
	}
	u, err := a.Store.UserByEmail(ctx, email)
	if err != nil {
		return nil, "", err
	}
	stored := decoy()
	if u != nil {
		stored = u.PasswordHash
	}
	if ok := security.CheckPassword(password, stored); !ok || u == nil {
		return nil, "", domain.Errorf(domain.Unauthorized, "Wrong email or password.")
	}
	return a.signIn(ctx, u.ID)
}

func (a *Accounts) signIn(ctx context.Context, userID int64) (*domain.User, string, error) {
	token := security.RandomToken()
	if err := a.Store.CreateSession(ctx, security.SHA256(token), userID, time.Now().Add(SessionDays*day)); err != nil {
		return nil, "", err
	}
	u, err := a.Store.UserByID(ctx, userID)
	return u, token, err
}

func (a *Accounts) SessionUser(ctx context.Context, token string) (*domain.User, error) {
	return a.Store.SessionUser(ctx, security.SHA256(token), time.Now())
}

func (a *Accounts) Logout(ctx context.Context, token string) error {
	return a.Store.DeleteSession(ctx, security.SHA256(token))
}

func (a *Accounts) SetPolicy(ctx context.Context, u *domain.User, data []byte) (domain.Policy, error) {
	p, err := domain.ParsePolicy(data)
	if err != nil {
		return p, err
	}
	return p, a.Store.SetPolicy(ctx, u.ID, p)
}

func checkPassword(u *domain.User, password string) error {
	if !security.CheckPassword(password, u.PasswordHash) {
		return domain.Errorf(domain.Forbidden, "Wrong password.")
	}
	return nil
}

// NewToken asks for the password: a borrowed session must not yield a long-lived token.
// The new token replaces the previous one.
func (a *Accounts) NewToken(ctx context.Context, u *domain.User, password string) (string, error) {
	if err := checkPassword(u, password); err != nil {
		return "", err
	}
	version, err := a.Store.NextTokenVersion(ctx, u.ID)
	if err != nil {
		return "", err
	}
	return security.SignToken(a.JWTSecret, u.ID, version, TokenDays)
}

func (a *Accounts) Delete(ctx context.Context, u *domain.User, password string) error {
	if err := checkPassword(u, password); err != nil {
		return err
	}
	return a.Store.DeleteUser(ctx, u.ID)
}

func (a *Accounts) TestEmail(ctx context.Context, u *domain.User) error {
	if a.Mail == nil {
		return domain.Errorf(domain.Conflict, "Email is not set up on the server.")
	}
	err := a.Mail.Send(ctx, u.Email, Mail{Subject: "Morning Edition test", Text: "Email alerts work.", HTML: "<p>Email alerts work.</p>"})
	if err != nil {
		slog.Error("mail test failed", "err", err)
		return domain.Errorf(domain.Unavailable, "The mail server refused the message. The administrator can see why in the logs.")
	}
	return nil
}

// AuthorizePublisher checks a publishing request: the user's own address plus a token issued to that user.
func (a *Accounts) AuthorizePublisher(ctx context.Context, endpointKey, authorization string) (*domain.User, error) {
	id, version, ok := security.ReadToken(a.JWTSecret, authorization)
	var u *domain.User
	if ok {
		var err error
		if u, err = a.Store.UserByID(ctx, id); err != nil {
			return nil, err
		}
	}
	// One answer for every failure, so addresses cannot be probed.
	if u == nil || u.TokenVersion != version || u.EndpointKey != endpointKey {
		return nil, domain.Errorf(domain.Unauthorized, "missing or invalid token for this address")
	}
	return u, nil
}
