package web

import (
	"net/http"
	"regexp"
	"time"

	"github.com/labstack/echo/v4"

	"newspaper/internal/app"
	"newspaper/internal/domain"
)

const smallBody = 4096

func user(c echo.Context) *domain.User { return c.Get("user").(*domain.User) }

var sessionRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func sessionToken(c echo.Context) string {
	if ck, err := c.Cookie("session"); err == nil && sessionRe.MatchString(ck.Value) {
		return ck.Value
	}
	return ""
}

func (s *Server) setSession(c echo.Context, value string, maxAge int) {
	c.SetCookie(&http.Cookie{Name: "session", Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		MaxAge: maxAge, Secure: s.SecureCookies})
}

// session lets signed-in people through. Everything behind it is scoped to their id.
func (s *Server) session(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		u, err := s.Accounts.SessionUser(c.Request().Context(), sessionToken(c))
		if err != nil {
			return err
		}
		if u == nil {
			return domain.Errorf(domain.Unauthorized, "Sign in to continue.")
		}
		c.Set("user", u)
		return next(c)
	}
}

// publisher lets an assistant through with its user's address and token.
func (s *Server) publisher(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		u, err := s.Accounts.AuthorizePublisher(c.Request().Context(), c.Param("key"), c.Request().Header.Get("Authorization"))
		if err != nil {
			return err
		}
		c.Set("user", u)
		return next(c)
	}
}

func (s *Server) signedIn(c echo.Context, u *domain.User, token string) error {
	s.setSession(c, token, app.SessionDays*86400)
	return c.JSON(http.StatusOK, s.Accounts.Profile(u))
}

var ok = map[string]bool{"ok": true}

// Publishing API

func (s *Server) publish(c echo.Context) error {
	u := user(c)
	if err := s.limit.allow("publish:"+itoa(u.ID), 10, time.Hour); err != nil {
		return err
	}
	data, err := readJSON(c, domain.MaxEditionLen, nil)
	if err != nil {
		return err
	}
	res, created, err := s.Editions.Publish(c.Request().Context(), u, data)
	if err != nil {
		return err
	}
	if created {
		return c.JSON(http.StatusCreated, res)
	}
	return c.JSON(http.StatusOK, res)
}

func (s *Server) history(c echo.Context) error {
	h, err := s.Editions.History(c.Request().Context(), user(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, h)
}

// edition serves both the publisher and the reader.
func (s *Server) edition(c echo.Context) error {
	if !domain.IsDate(c.Param("date")) {
		return domain.Errorf(domain.NotFound, "not found")
	}
	e, err := s.Editions.Edition(c.Request().Context(), user(c), c.Param("date"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, e)
}

// Accounts

func (s *Server) authConfig(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{"signup": s.Accounts.Mail != nil, "domains": s.Accounts.AllowedDomains})
}

func (s *Server) signup(c echo.Context) error {
	if err := s.limit.allow("signup:"+c.RealIP(), 5, time.Hour); err != nil {
		return err
	}
	var body struct{ Username, Email, Password string }
	if _, err := readJSON(c, smallBody, &body); err != nil {
		return err
	}
	if email, err := domain.CleanEmail(body.Email); err == nil {
		if err := s.limit.allow("signup-mail:"+email, 3, time.Hour); err != nil {
			return err
		}
	}
	if err := s.Accounts.Signup(c.Request().Context(), body.Username, body.Email, body.Password); err != nil {
		return err
	}
	return c.JSON(http.StatusAccepted, ok)
}

func (s *Server) confirm(c echo.Context) error {
	if err := s.limit.allow("confirm:"+c.RealIP(), 10, 15*time.Minute); err != nil {
		return err
	}
	var body struct{ Token, Password string }
	if _, err := readJSON(c, smallBody, &body); err != nil {
		return err
	}
	u, token, err := s.Accounts.Confirm(c.Request().Context(), body.Token, body.Password)
	if err != nil {
		return err
	}
	return s.signedIn(c, u, token)
}

func (s *Server) login(c echo.Context) error {
	ip := c.RealIP()
	if err := s.limit.allow("login:"+ip, 30, 15*time.Minute); err != nil {
		return err
	}
	var body struct{ Email, Password string }
	if _, err := readJSON(c, smallBody, &body); err != nil {
		return err
	}
	email, err := domain.CleanEmail(body.Email)
	if err != nil {
		return err
	}
	if err := s.limit.allow("login:"+ip+":"+email, 8, 15*time.Minute); err != nil {
		return err
	}
	u, token, err := s.Accounts.Login(c.Request().Context(), email, body.Password)
	if err != nil {
		return err
	}
	return s.signedIn(c, u, token)
}

func (s *Server) logout(c echo.Context) error {
	if _, err := readJSON(c, smallBody, nil); err != nil {
		return err
	}
	if err := s.Accounts.Logout(c.Request().Context(), sessionToken(c)); err != nil {
		return err
	}
	s.setSession(c, "", -1)
	return c.JSON(http.StatusOK, ok)
}

func (s *Server) profile(c echo.Context) error {
	return c.JSON(http.StatusOK, s.Accounts.Profile(user(c)))
}

func (s *Server) editions(c echo.Context) error {
	list, err := s.Editions.List(c.Request().Context(), user(c),
		app.Query{Q: c.QueryParam("q"), Date: c.QueryParam("date"), Subject: c.QueryParam("subject")})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, list)
}

func (s *Server) subjects(c echo.Context) error {
	list, err := s.Editions.Subjects(c.Request().Context(), user(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, list)
}

func (s *Server) setPolicy(c echo.Context) error {
	data, err := readJSON(c, smallBody, nil)
	if err != nil {
		return err
	}
	p, err := s.Accounts.SetPolicy(c.Request().Context(), user(c), data)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"policy": p})
}

func (s *Server) password(c echo.Context) (string, error) {
	if err := s.limit.allow("secret:"+itoa(user(c).ID), 8, 15*time.Minute); err != nil {
		return "", err
	}
	var body struct{ Password string }
	_, err := readJSON(c, smallBody, &body)
	return body.Password, err
}

func (s *Server) newToken(c echo.Context) error {
	password, err := s.password(c)
	if err != nil {
		return err
	}
	token, err := s.Accounts.NewToken(c.Request().Context(), user(c), password)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"token": token})
}

func (s *Server) deleteAccount(c echo.Context) error {
	password, err := s.password(c)
	if err != nil {
		return err
	}
	if err := s.Accounts.Delete(c.Request().Context(), user(c), password); err != nil {
		return err
	}
	s.setSession(c, "", -1)
	return c.JSON(http.StatusOK, ok)
}

func (s *Server) testEmail(c echo.Context) error {
	if err := s.limit.allow("test:"+itoa(user(c).ID), 5, 10*time.Minute); err != nil {
		return err
	}
	if _, err := readJSON(c, smallBody, nil); err != nil {
		return err
	}
	if err := s.Accounts.TestEmail(c.Request().Context(), user(c)); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ok)
}

// Push notifications

func (s *Server) pushKey(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"key": s.VAPIDPublicKey})
}

func (s *Server) subscribe(c echo.Context) error {
	var sub app.Subscription
	if _, err := readJSON(c, smallBody, &sub); err != nil {
		return err
	}
	if err := s.Alerts.Subscribe(c.Request().Context(), user(c), sub); err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, ok)
}

type endpointBody struct{ Endpoint string }

func (s *Server) unsubscribe(c echo.Context) error {
	var body endpointBody
	if _, err := readJSON(c, smallBody, &body); err != nil {
		return err
	}
	if err := s.Alerts.Unsubscribe(c.Request().Context(), user(c), body.Endpoint); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ok)
}

func (s *Server) testPush(c echo.Context) error {
	if err := s.limit.allow("test:"+itoa(user(c).ID), 5, 10*time.Minute); err != nil {
		return err
	}
	var body endpointBody
	if _, err := readJSON(c, smallBody, &body); err != nil {
		return err
	}
	if err := s.Alerts.TestPush(c.Request().Context(), user(c), body.Endpoint); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, ok)
}
