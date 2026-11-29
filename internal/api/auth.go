package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/technoprodev/universal-admin/internal/config"
)

const (
	sessionCookie = "ua_session"
	sessionLength = 7 * 24 * time.Hour
)

// sessions signs a cookie holding the username and expiry. Nothing is kept
// on the server, so a restart with a new secret logs everyone out.
type sessions struct {
	secret []byte
	users  map[string]string // username -> bcrypt hash
	now    func() time.Time
}

func newSessions(users []config.User, secret []byte) *sessions {
	if len(secret) == 0 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			panic(err)
		}
	}
	s := &sessions{secret: secret, users: map[string]string{}, now: time.Now}
	for _, u := range users {
		s.users[u.Username] = u.PasswordHash
	}
	return s
}

func (s *sessions) enabled() bool { return len(s.users) > 0 }

// dummyHash is compared against when the username is unknown, so a wrong
// username takes as long as a wrong password.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not a real password"), bcrypt.DefaultCost)

func (s *sessions) check(username, password string) bool {
	hash, ok := s.users[username]
	if !ok {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *sessions) sign(payload string) string {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *sessions) token(username string) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(username)) + "." + strconv.FormatInt(s.now().Add(sessionLength).Unix(), 10)
	return payload + "." + s.sign(payload)
}

// user returns the logged-in username, or "" when the cookie is missing,
// forged, expired, or names a user no longer in the config.
func (s *sessions) user(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	i := strings.LastIndex(c.Value, ".")
	if i < 0 {
		return ""
	}
	payload, sig := c.Value[:i], c.Value[i+1:]
	if subtle.ConstantTimeCompare([]byte(sig), []byte(s.sign(payload))) != 1 {
		return ""
	}
	name64, exp, ok := strings.Cut(payload, ".")
	if !ok {
		return ""
	}
	expires, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || s.now().Unix() > expires {
		return ""
	}
	name, err := base64.RawURLEncoding.DecodeString(name64)
	if err != nil {
		return ""
	}
	if _, ok := s.users[string(name)]; !ok {
		return ""
	}
	return string(name)
}

func (s *sessions) setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
	})
}
