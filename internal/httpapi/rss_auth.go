package httpapi

import "net/http"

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

	userMatch := constantTimeCredentialCompare(username, cfg.RSSAuthUsername)
	passwordMatch := constantTimeCredentialCompare(password, cfg.RSSAuthPassword)

	return userMatch&passwordMatch == 1
}
