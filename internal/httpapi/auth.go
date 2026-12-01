package httpapi

import "net/http"

// Owned by the auth/server writer: login, logout, session, middleware,
// login limiter, RSS route, health, static SPA.

type loginLimiter struct{}

func newLoginLimiter(any) *loginLimiter { return &loginLimiter{} }

func notImplemented(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "not implemented", http.StatusNotImplemented)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request)   { notImplemented(w, r) }
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request)  { notImplemented(w, r) }
func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func (s *Server) handleRSS(w http.ResponseWriter, r *http.Request)     { notImplemented(w, r) }
func (s *Server) staticHandler() http.Handler                          { return http.HandlerFunc(notImplemented) }
func (s *Server) requireSession(h http.Handler) http.Handler           { return h }
func (s *Server) checkCSRF(h http.Handler) http.Handler                { return h }
func (s *Server) securityHeaders(h http.Handler) http.Handler          { return h }
