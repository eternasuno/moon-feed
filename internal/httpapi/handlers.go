package httpapi

import (
	"errors"
	"net/http"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/scriptdocs"
	"github.com/eternasuno/moon-feed/internal/settings"
)

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Settings.Get())
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var v settings.Settings
	if err := decodeJSON(w, r, &v, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	if err := s.Settings.Save(r.Context(), v); err != nil {
		var validation *settings.ValidationError
		if errors.As(err, &validation) {
			err = apperr.Validation(validation.Field, validation.Message)
		}

		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, v)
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
