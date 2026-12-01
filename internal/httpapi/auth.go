package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
)

const (
	sessionCookieName = "moonfeed_session"
	sessionLifetime   = 30 * 24 * time.Hour
	loginRefill       = time.Minute / 10
	loginCapacity     = time.Minute
)

type loginLimiter struct {
	mu        sync.Mutex
	clock     clock.Clock
	updatedAt time.Time
	credit    time.Duration
}

func newLoginLimiter(c clock.Clock) *loginLimiter {
	return &loginLimiter{clock: c, credit: loginCapacity}
}

func (l *loginLimiter) check(password, configured string) error {
	provided := sha256.Sum256([]byte(password))
	expected := sha256.Sum256([]byte(configured))

	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.clock.Now()
	if now.After(l.updatedAt) {
		l.credit += min(now.Sub(l.updatedAt), loginCapacity-l.credit)
		l.updatedAt = now
	}

	if l.credit < loginRefill {
		return &apperr.Error{Code: apperr.CodeRateLimited, Message: "too many login attempts"}
	}

	if subtle.ConstantTimeCompare(provided[:], expected[:]) == 1 {
		return nil
	}

	l.credit -= loginRefill

	return &apperr.Error{Code: apperr.CodeUnauthorized, Message: "invalid password"}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if err := s.validateCSRF(r); err != nil {
		s.writeError(w, r, err)

		return
	}

	password, err := readLoginPassword(w, r)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	if err := s.limiter.check(password, s.Config.Password); err != nil {
		s.writeError(w, r, err)

		return
	}

	expires := s.Clock.Now().Add(sessionLifetime)
	payload := strconv.FormatInt(expires.UnixMilli(), 10)
	cookie := s.sessionCookie()
	cookie.Value = payload + "." + base64.RawURLEncoding.EncodeToString(s.signSession(payload))
	cookie.Expires = expires
	cookie.MaxAge = int(sessionLifetime / time.Second)
	http.SetCookie(w, cookie)
	w.WriteHeader(http.StatusNoContent)
}

func readLoginPassword(w http.ResponseWriter, r *http.Request) (string, error) {
	var body struct {
		Password *string `json:"password"`
	}

	if err := decodeJSON(w, r, &body, maxBodyBytes); err != nil {
		return "", apperr.Validation("", "invalid JSON body")
	}

	if body.Password == nil {
		return "", apperr.Validation("password", "password is required")
	}

	return *body.Password, nil
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeSession(w, r) {
		return
	}

	if err := s.validateCSRF(r); err != nil {
		s.writeError(w, r, err)

		return
	}

	cookie := s.sessionCookie()
	cookie.Expires = time.Unix(0, 0).UTC()
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeSession(w, r) {
		return
	}

	writeJSON(w, http.StatusOK, struct {
		Authenticated bool `json:"authenticated"`
	}{Authenticated: true})
}

func (s *Server) sessionCookie() *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.Config.AppURL.Scheme == "https",
		SameSite: http.SameSiteLaxMode,
	}
}

func (s *Server) signSession(payload string) []byte {
	mac := hmac.New(sha256.New, s.Config.SessionSecret)
	_, _ = mac.Write([]byte(payload))

	return mac.Sum(nil)
}

func (s *Server) hasSession(r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return false
	}

	payload, signature, ok := strings.Cut(cookie.Value, ".")
	if !ok {
		return false
	}

	decoded, err := base64.RawURLEncoding.Strict().DecodeString(signature)
	if err != nil || !hmac.Equal(s.signSession(payload), decoded) {
		return false
	}

	expires, err := strconv.ParseInt(payload, 10, 64)

	return err == nil && s.Clock.Now().UnixMilli() < expires
}

func (s *Server) authorizeSession(w http.ResponseWriter, r *http.Request) bool {
	if s.hasSession(r) {
		return true
	}

	s.writeError(w, r, &apperr.Error{Code: apperr.CodeUnauthorized, Message: "authentication required"})

	return false
}

func (s *Server) requireSession(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.authorizeSession(w, r) {
			return
		}

		h.ServeHTTP(w, r)
	})
}

func (s *Server) checkCSRF(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := s.validateCSRF(r); err != nil {
			s.writeError(w, r, err)

			return
		}

		h.ServeHTTP(w, r)
	})
}

func (s *Server) validateCSRF(r *http.Request) error {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		return &apperr.Error{Code: apperr.CodeForbidden, Message: "application/json content type required"}
	}

	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return nil
	}

	if len(origins) != 1 || origins[0] != s.Config.AppURL.String() {
		return &apperr.Error{Code: apperr.CodeForbidden, Message: "origin does not match application URL"}
	}

	return nil
}

func (s *Server) securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			header.Set("Cache-Control", "no-store")
		}

		if r.URL.Path != "/healthz" && !isRSSRequest(r) {
			header.Set("Content-Security-Policy", "default-src 'self'; frame-src 'self'; img-src * data:; style-src 'self' 'unsafe-inline'")
		}

		h.ServeHTTP(w, r)
	})
}

func isRSSRequest(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}

	if strings.Count(r.URL.EscapedPath(), "/") != 2 {
		return false
	}

	file, ok := strings.CutPrefix(r.URL.Path, "/feeds/")

	return ok && strings.HasSuffix(file, ".xml") && !strings.Contains(file, "/")
}
