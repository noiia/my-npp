package domain

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type User struct {
	ID           int64
	Username     string
	Email        string
	PasswordHash string
	EndpointKey  string
	TokenVersion int
	Policy       Policy
}

var (
	emailRe   = regexp.MustCompile(`^[^\s@<>,;:"()\[\]\\]+@[a-z0-9-]+(\.[a-z0-9-]+)+$`)
	controlRe = regexp.MustCompile(`[\p{Cc}\p{Cf}]`)
)

func CleanEmail(v string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(v))
	if len(email) > 254 || !emailRe.MatchString(email) {
		return "", fail("Enter a valid email address.")
	}
	return email, nil
}

// DomainAllowed: allowed holds lowercase domains, or "*" for any. Subdomains are not implied.
func DomainAllowed(email string, allowed []string) bool {
	return slices.Contains(allowed, "*") || slices.Contains(allowed, email[strings.LastIndex(email, "@")+1:])
}

func CleanUsername(v string) (string, error) {
	name := strings.TrimSpace(v)
	if n := utf8.RuneCountInString(name); n < 1 || n > 40 || controlRe.MatchString(name) {
		return "", fail("Choose a username of 1 to 40 characters.")
	}
	return name, nil
}

func CleanPassword(v string) (string, error) {
	if n := utf8.RuneCountInString(v); n < 12 || n > 200 {
		return "", fail("Use a password of at least 12 characters.")
	}
	return v, nil
}
