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
	LLMAPIKey        string `json:"llm_api_key"`
	RSSAuthPassword  string `json:"rss_auth_password"`
}

// settingsInput keeps a secret when it is omitted or null; an empty string clears it.
type settingsInput struct {
	settings.Settings
	BrowserlessToken *string `json:"browserless_token"`
	LLMAPIKey        *string `json:"llm_api_key"`
	RSSAuthPassword  *string `json:"rss_auth_password"`
}

func maskSettings(v settings.Settings) settingsView {
	return settingsView{
		Settings:         v,
		BrowserlessToken: settings.Mask(v.BrowserlessToken),
		LLMAPIKey:        settings.Mask(v.LLMAPIKey),
		RSSAuthPassword:  settings.Mask(v.RSSAuthPassword),
	}
}

func keepSecret(input *string, current string) string {
	if input == nil {
		return current
	}

	return *input
}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, maskSettings(s.Settings.Get()))
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var input settingsInput
	if err := decodeJSON(w, r, &input); err != nil {
		s.writeError(w, r, err)

		return
	}

	v, current := input.Settings, s.Settings.Get()
	v.BrowserlessToken = keepSecret(input.BrowserlessToken, current.BrowserlessToken)
	v.LLMAPIKey = keepSecret(input.LLMAPIKey, current.LLMAPIKey)
	v.RSSAuthPassword = keepSecret(input.RSSAuthPassword, current.RSSAuthPassword)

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

func handleScriptDocs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write(scriptdocs.Markdown())
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	s.writeError(w, r, apperr.ErrNotFound)
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("ok"))
}
