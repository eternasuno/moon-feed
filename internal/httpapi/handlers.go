package httpapi

import (
	"errors"
	"net/http"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/scriptdocs"
	"github.com/eternasuno/moon-feed/internal/settings"
)

// settingsView shows secrets only as masks.
type settingsView struct {
	settings.Settings
	BrowserlessToken string `json:"browserless_token"`
}

// settingsInput keeps a secret when it is omitted or null; an empty string clears it.
type settingsInput struct {
	settings.Settings
	BrowserlessToken *string `json:"browserless_token"`
}

func maskSettings(v settings.Settings) settingsView {
	return settingsView{Settings: v, BrowserlessToken: settings.Mask(v.BrowserlessToken)}
}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, maskSettings(s.Settings.Get()))
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var input settingsInput
	if err := decodeJSON(w, r, &input, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	v := input.Settings
	v.BrowserlessToken = s.Settings.Get().BrowserlessToken
	if input.BrowserlessToken != nil {
		v.BrowserlessToken = *input.BrowserlessToken
	}

	if err := s.Settings.Save(r.Context(), v); err != nil {
		var validation *settings.ValidationError
		if errors.As(err, &validation) {
			err = apperr.Validation(validation.Field, validation.Message)
		}

		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, maskSettings(v))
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
