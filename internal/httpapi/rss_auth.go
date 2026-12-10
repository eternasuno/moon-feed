package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
)

func (s *server) authorizeRSS(w http.ResponseWriter, r *http.Request) bool {
	if s.matchesRSSBasicAuth(r) {
		w.Header().Set("Cache-Control", "private, no-cache")

		return true
	}

	w.Header().Set("WWW-Authenticate", `Basic realm="Moonfeed", charset="UTF-8"`)
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "unauthorized", http.StatusUnauthorized)

	return false
}

func (s *server) matchesRSSBasicAuth(r *http.Request) bool {
	cfg := s.Settings.Get()
	if cfg.RSSAuthUsername == "" || cfg.RSSAuthPassword == "" {
		return false
	}

	username, password, ok := r.BasicAuth()
	if !ok {
		return false
	}

	providedUser := sha256.Sum256([]byte(username))
	configuredUser := sha256.Sum256([]byte(cfg.RSSAuthUsername))
	providedPassword := sha256.Sum256([]byte(password))
	configuredPassword := sha256.Sum256([]byte(cfg.RSSAuthPassword))
	userMatch := subtle.ConstantTimeCompare(providedUser[:], configuredUser[:])
	passwordMatch := subtle.ConstantTimeCompare(providedPassword[:], configuredPassword[:])

	return userMatch&passwordMatch == 1
}
