package httpapi

import (
	"net/http"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/scriptdocs"
	"github.com/eternasuno/moon-feed/internal/settings"
)

// Owned by the handlers writer: feeds, items, processor, upstream-info,
// trial, settings, script docs.

func (s *Server) handleUpstreamInfo(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func (s *Server) handleListFeeds(w http.ResponseWriter, r *http.Request)    { notImplemented(w, r) }
func (s *Server) handleCreateFeed(w http.ResponseWriter, r *http.Request)   { notImplemented(w, r) }
func (s *Server) handleGetFeed(w http.ResponseWriter, r *http.Request)      { notImplemented(w, r) }
func (s *Server) handleUpdateFeed(w http.ResponseWriter, r *http.Request)   { notImplemented(w, r) }
func (s *Server) handleDeleteFeed(w http.ResponseWriter, r *http.Request)   { notImplemented(w, r) }
func (s *Server) handleFeedItems(w http.ResponseWriter, r *http.Request)    { notImplemented(w, r) }
func (s *Server) handleGetProcessor(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func (s *Server) handleSaveProcessor(w http.ResponseWriter, r *http.Request) {
	notImplemented(w, r)
}
func (s *Server) handleTrialSamples(w http.ResponseWriter, r *http.Request) { notImplemented(w, r) }
func (s *Server) handleTrialRun(w http.ResponseWriter, r *http.Request)     { notImplemented(w, r) }

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Settings.Get())
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var v settings.Settings
	if err := decodeJSON(r, &v); err != nil {
		s.writeError(w, r, err)

		return
	}

	if err := s.Settings.Save(r.Context(), v); err != nil {
		s.writeError(w, r, err)

		return
	}

	s.OnSettingsChanged()
	s.OnScheduleChanged()
	writeJSON(w, http.StatusOK, s.Settings.Get())
}

func (s *Server) handleScriptDocs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write(scriptdocs.Markdown())
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	s.writeError(w, r, apperr.ErrNotFound)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("ok"))
}
