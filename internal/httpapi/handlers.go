package httpapi

import (
	"errors"
	"net/http"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/scriptdocs"
	"github.com/eternasuno/moon-feed/internal/settings"
)

// settingsInput keeps a secret when it is omitted or null; an empty string clears it.
type settingsInput struct {
	settings.Settings
	BrowserlessToken *string `json:"browserless_token"`
	LLMAPIKey        *string `json:"llm_api_key"`
	DecisionAPIKey   *string `json:"decision_api_key"`
	RSSAuthPassword  *string `json:"rss_auth_password"`
}

func maskSettings(v settings.Settings) settings.Settings {
	v.BrowserlessToken = settings.Mask(v.BrowserlessToken)
	v.LLMAPIKey = settings.Mask(v.LLMAPIKey)
	v.DecisionAPIKey = settings.Mask(v.DecisionAPIKey)
	v.RSSAuthPassword = settings.Mask(v.RSSAuthPassword)

	return v
}

func keepSecret(input *string, current string) string {
	if input == nil {
		return current
	}

	return *input
}

func (s *server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, maskSettings(s.Settings.Get()))
}

func (s *server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var input settingsInput
	if err := decodeJSON(w, r, &input); err != nil {
		s.writeError(w, r, err)

		return
	}

	v, err := s.Settings.Update(r.Context(), func(current settings.Settings) settings.Settings {
		v := input.Settings
		v.BrowserlessToken = keepSecret(input.BrowserlessToken, current.BrowserlessToken)
		v.LLMAPIKey = keepSecret(input.LLMAPIKey, current.LLMAPIKey)
		v.DecisionAPIKey = keepSecret(input.DecisionAPIKey, current.DecisionAPIKey)
		v.RSSAuthPassword = keepSecret(input.RSSAuthPassword, current.RSSAuthPassword)

		return v
	})
	if err != nil {
		var validation *settings.ValidationError
		if errors.As(err, &validation) {
			err = apperr.Validation(validation.Field, validation.Message)
		}

		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, maskSettings(v))
}

func (*server) handleScriptDocs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write(scriptdocs.Markdown())
}

func (s *server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	s.writeError(w, r, apperr.ErrNotFound)
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("ok"))
}
