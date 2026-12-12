// Package web is the HTTP adapter: an Echo server for the JSON API and the React app.
package web

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"github.com/labstack/echo/v4"

	"newspaper/internal/app"
	"newspaper/internal/domain"
)

type Server struct {
	Accounts       *app.Accounts
	Editions       *app.Editions
	Alerts         *app.Alerts
	VAPIDPublicKey string
	PublicDir      string
	SecureCookies  bool

	limit *rateLimiter
}

func init() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	_ = mime.AddExtensionType(".woff2", "font/woff2")
}

const csp = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"font-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"

// New builds the Echo instance with every route.
func New(s *Server) *echo.Echo {
	s.limit = newRateLimiter()
	e := echo.New()
	e.HideBanner, e.HidePort = true, true
	// Behind the reverse proxy, the rightmost untrusted forwarded address is the real client.
	e.IPExtractor = echo.ExtractIPFromXFFHeader()
	e.HTTPErrorHandler = errorHandler
	e.Pre(samePath, securityHeaders)

	e.GET("/healthz", func(c echo.Context) error { return c.String(http.StatusOK, "ok") })

	api := e.Group("/api", noStore)
	pub := api.Group("/publish/:key", s.publisher)
	pub.POST("/editions", s.publish)
	pub.GET("/history", s.history)
	pub.GET("/editions/:date", s.edition)

	api.GET("/auth/config", s.authConfig)
	api.POST("/auth/signup", s.signup)
	api.POST("/auth/confirm", s.confirm)
	api.POST("/auth/login", s.login)
	api.POST("/auth/logout", s.logout)

	me := api.Group("", s.session) // also answers 401 to unknown /api paths when signed out
	me.GET("/me", s.profile)
	me.GET("/editions", s.editions)
	me.GET("/editions/:date", s.edition)
	me.GET("/subjects", s.subjects)
	me.POST("/me/policy", s.setPolicy)
	me.POST("/me/token", s.newToken)
	me.POST("/me/delete", s.deleteAccount)
	me.POST("/me/test-email", s.testEmail)
	me.GET("/push/key", s.pushKey)
	me.POST("/push/subscribe", s.subscribe)
	me.POST("/push/unsubscribe", s.unsubscribe)
	me.POST("/push/test", s.testPush)

	e.GET("/*", s.static)
	return e
}

var status = map[domain.Kind]int{
	domain.Invalid: http.StatusBadRequest, domain.Unauthorized: http.StatusUnauthorized, domain.Forbidden: http.StatusForbidden,
	domain.NotFound: http.StatusNotFound, domain.Conflict: http.StatusConflict, domain.TooMany: http.StatusTooManyRequests,
	domain.Unavailable: http.StatusBadGateway,
}

func errorHandler(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}
	code, msg := http.StatusInternalServerError, "internal error"
	var de *domain.Error
	var he *echo.HTTPError
	switch {
	case errors.As(err, &de):
		code, msg = status[de.Kind], de.Msg
	case errors.As(err, &he):
		code, msg = he.Code, http.StatusText(he.Code)
		if m, ok := he.Message.(string); ok {
			msg = m
		}
	default:
		slog.Error("request failed", "path", c.Request().URL.Path, "err", err)
	}
	if code == http.StatusNotFound && msg == "Not Found" {
		msg = "not found"
	}
	_ = c.JSON(code, map[string]string{"error": msg})
}

// samePath refuses paths the reverse proxy could read differently (backslashes, dot segments).
func samePath(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		raw, _, _ := strings.Cut(c.Request().RequestURI, "?")
		if strings.Contains(raw, `\`) || strings.Contains(strings.ToLower(raw), "%5c") {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid path")
		}
		for _, seg := range strings.Split(raw, "/") {
			seg = strings.ReplaceAll(strings.ToLower(seg), "%2e", ".")
			if seg == "." || seg == ".." {
				return echo.NewHTTPError(http.StatusBadRequest, "invalid path")
			}
		}
		return next(c)
	}
}

func securityHeaders(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		h := c.Response().Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", csp)
		return next(c)
	}
}

func noStore(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return next(c)
	}
}

// readJSON reads a JSON body of at most limit bytes into v (nil to only read it).
// Requiring JSON forces a CORS preflight, so other websites cannot post with a user's cookie.
func readJSON(c echo.Context, limit int64, v any) ([]byte, error) {
	if !strings.HasPrefix(c.Request().Header.Get("Content-Type"), "application/json") {
		return nil, echo.NewHTTPError(http.StatusUnsupportedMediaType, "send application/json")
	}
	data, err := io.ReadAll(http.MaxBytesReader(c.Response(), c.Request().Body, limit))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return nil, echo.NewHTTPError(http.StatusRequestEntityTooLarge, "body larger than "+itoa(limit)+" bytes")
	}
	if err != nil {
		return nil, err
	}
	if v != nil && len(strings.TrimSpace(string(data))) > 0 {
		if err := json.Unmarshal(data, v); err != nil {
			return nil, echo.NewHTTPError(http.StatusBadRequest, "invalid JSON")
		}
	}
	return data, nil
}

// static serves the React app. Paths without an extension are app routes and get index.html.
func (s *Server) static(c echo.Context) error {
	p := path.Clean("/" + c.Request().URL.Path)
	file := filepath.Join(s.PublicDir, filepath.FromSlash(p))
	if path.Ext(p) == "" {
		file = filepath.Join(s.PublicDir, "index.html")
	}
	cache := "no-cache"
	if strings.HasPrefix(p, "/assets/") {
		cache = "public, max-age=31536000, immutable" // file names carry a content hash
	}
	c.Response().Header().Set("Cache-Control", cache)
	return c.File(file)
}
