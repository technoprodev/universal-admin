package api

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/technoprodev/universal-admin/internal/config"
)

const (
	sessionCookie = "ua_session"
	sessionLength = 12 * time.Hour
	// After maxFails wrong passwords for one account within failWindow,
	// further tries wait: guessing a password through the page gets slow.
	maxFails   = 5
	failWindow = 10 * time.Minute
)

// sessions keeps a login in a cookie: the database account's name and
// password, encrypted with the server's key, so nothing is kept on the
// server and a restart keeps people logged in.
type sessions struct {
	aead cipher.AEAD
	now  func() time.Time

	mu    sync.Mutex
	fails map[string][]time.Time
}

type credentials struct {
	System   string `json:"y,omitempty"` // when people pick the database type
	Server   string `json:"s,omitempty"` // when people type the server
	Username string `json:"u"`
	Password string `json:"p"`
	Expires  int64  `json:"e"`
}

func (c credentials) login() config.Login {
	return config.Login{System: c.System, Server: c.Server, Username: c.Username, Password: c.Password}
}

func newSessions(secret []byte) *sessions {
	if len(secret) == 0 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			panic(err)
		}
	}
	key := sha256.Sum256(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return &sessions{aead: aead, now: time.Now, fails: map[string][]time.Time{}}
}

func (s *sessions) token(l config.Login) string {
	plain, _ := json.Marshal(credentials{l.System, l.Server, l.Username, l.Password, s.now().Add(sessionLength).Unix()})
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(s.aead.Seal(nonce, nonce, plain, nil))
}

// read returns the logged-in account, or ok false when the cookie is
// missing, forged or expired.
func (s *sessions) read(r *http.Request) (c credentials, ok bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return c, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	n := s.aead.NonceSize()
	if err != nil || len(raw) <= n {
		return c, false
	}
	plain, err := s.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil || json.Unmarshal(plain, &c) != nil || c.Username == "" || s.now().Unix() > c.Expires {
		return credentials{}, false
	}
	return c, true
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

// waiting says whether an account has had too many wrong passwords lately.
func (s *sessions) waiting(username string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	recent := s.fails[username][:0]
	for _, t := range s.fails[username] {
		if s.now().Sub(t) < failWindow {
			recent = append(recent, t)
		}
	}
	s.fails[username] = recent
	return len(recent) >= maxFails
}

func (s *sessions) failed(username string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fails[username] = append(s.fails[username], s.now())
}

func (s *sessions) succeeded(username string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.fails, username)
}
