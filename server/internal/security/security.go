// Package security holds the crypto primitives: password hashing, random tokens and publishing tokens.
// Formats match the earlier Node version, so existing databases and tokens stay valid.
package security

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/scrypt"
	"golang.org/x/text/unicode/norm"
)

const (
	issuer   = "newspaper"
	audience = "newspaper:publish"
)

var b64 = base64.RawURLEncoding

func RandomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails on supported platforms
	return b64.EncodeToString(b)
}

func RandomSalt() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return b64.EncodeToString(b)
}

func SHA256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// EndpointKey is the public part of a user's publishing address. It identifies; the token authorises.
func EndpointKey(username, salt string) string { return SHA256(username + ":" + salt)[:32] }

func derive(password string, salt []byte) ([]byte, error) {
	return scrypt.Key([]byte(norm.NFKC.String(password)), salt, 1<<15, 8, 1, 32)
}

func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	key, err := derive(password, salt)
	if err != nil {
		return "", err
	}
	return b64.EncodeToString(salt) + "." + b64.EncodeToString(key), nil
}

func CheckPassword(password, stored string) bool {
	salt, hash, ok := strings.Cut(stored, ".")
	s, err1 := b64.DecodeString(salt)
	want, err2 := b64.DecodeString(hash)
	if !ok || err1 != nil || err2 != nil {
		return false
	}
	got, err := derive(password, s)
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

type claims struct {
	Ver int `json:"ver"`
	jwt.RegisteredClaims
}

// SignToken issues a publishing token. Raising the user's token version revokes it.
func SignToken(secret string, userID int64, version int, days int) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims{Ver: version, RegisteredClaims: jwt.RegisteredClaims{
		Subject: strconv.FormatInt(userID, 10), Issuer: issuer, Audience: jwt.ClaimStrings{audience},
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(days) * 24 * time.Hour)),
	}}).SignedString([]byte(secret))
}

var bearer = regexp.MustCompile(`(?i)^Bearer\s+(\S+)$`)

// ReadToken returns the user id and token version of a valid Authorization header.
func ReadToken(secret, header string) (userID int64, version int, ok bool) {
	m := bearer.FindStringSubmatch(header)
	if m == nil {
		return 0, 0, false
	}
	var c claims
	_, err := jwt.ParseWithClaims(m[1], &c, func(*jwt.Token) (any, error) { return []byte(secret), nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithAudience(audience), jwt.WithExpirationRequired())
	if err != nil {
		return 0, 0, false
	}
	id, err := strconv.ParseInt(c.Subject, 10, 64)
	return id, c.Ver, err == nil
}
