package settings

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

// ValidationError identifies an invalid settings key.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

// Validate returns the first settings validation error.
func (s Settings) Validate() error {
	switch {
	case s.Concurrency < 1 || s.Concurrency > 8:
		return &ValidationError{"concurrency", "must be between 1 and 8"}
	case s.DefaultIntervalMin < MinIntervalMin || s.DefaultIntervalMin > MaxIntervalMin:
		return &ValidationError{"default_interval_min", rangeMessage(MinIntervalMin, MaxIntervalMin, "minutes")}
	case s.DefaultMaxItems < 1 || s.DefaultMaxItems > 500:
		return &ValidationError{"default_max_items", "must be between 1 and 500"}
	case s.DefaultTimeoutSec < MinTimeoutSec || s.DefaultTimeoutSec > MaxTimeoutSec:
		return &ValidationError{"default_timeout_sec", rangeMessage(MinTimeoutSec, MaxTimeoutSec, "seconds")}
	case s.DefaultMemoryMiB < MinMemoryMiB || s.DefaultMemoryMiB > MaxMemoryMiB:
		return &ValidationError{"default_memory_mib", rangeMessage(MinMemoryMiB, MaxMemoryMiB, "MiB")}
	case s.DefaultCacheMiB < MinCacheMiB || s.DefaultCacheMiB > MaxCacheMiB:
		return &ValidationError{"default_cache_mib", rangeMessage(MinCacheMiB, MaxCacheMiB, "MiB")}
	case strings.TrimSpace(s.UserAgent) == "":
		return &ValidationError{"user_agent", "must not be empty"}
	case strings.ContainsFunc(s.UserAgent, invalidHeaderChar):
		return &ValidationError{"user_agent", "must not contain control characters other than tab"}
	}

	if err := s.validateBrowserless(); err != nil {
		return err
	}

	if err := s.validateLLM(); err != nil {
		return err
	}

	if err := s.validateDecision(); err != nil {
		return err
	}

	return s.validateRSSAuth()
}

func (s Settings) validateBrowserless() error {
	switch {
	case s.BrowserlessEndpoint != "" && !isServiceURL(s.BrowserlessEndpoint):
		return &ValidationError{"browserless_endpoint", "must be an http or https URL without query or fragment"}
	case strings.ContainsFunc(s.BrowserlessToken, invalidHeaderChar):
		return &ValidationError{"browserless_token", "must not contain control characters other than tab"}
	}

	return nil
}

func (s Settings) validateLLM() error {
	switch {
	case s.LLMBaseURL != "" && !isServiceURL(s.LLMBaseURL):
		return &ValidationError{"llm_base_url", "must be an http or https URL without query or fragment"}
	case strings.ContainsFunc(s.LLMAPIKey, invalidHeaderChar):
		return &ValidationError{"llm_api_key", "must not contain control characters other than tab"}
	case s.LLMTimeoutSec < 5 || s.LLMTimeoutSec > 600:
		return &ValidationError{"llm_timeout_sec", "must be between 5 and 600 seconds"}
	case s.LLMDailyTokenLimit < 0:
		return &ValidationError{"llm_daily_token_limit", "must not be negative"}
	}

	return nil
}

// validateComplete applies the save-only rule that a configured service URL
// needs a model and an API key.
func (s Settings) validateComplete() error {
	if err := requireService("llm_base_url", s.LLMBaseURL, "llm_model", s.LLMModel, "llm_api_key", s.LLMAPIKey); err != nil {
		return err
	}

	return requireService("decision_url", s.DecisionURL, "decision_model", s.DecisionModel, "decision_api_key", s.DecisionAPIKey)
}

func requireService(urlField, url, modelField, model, keyField, key string) error {
	switch {
	case url == "":
		return nil
	case strings.TrimSpace(model) == "":
		return &ValidationError{modelField, "required when " + urlField + " is set"}
	case key == "":
		return &ValidationError{keyField, "required when " + urlField + " is set"}
	}

	return nil
}

func (s Settings) validateDecision() error {
	switch {
	case s.DecisionURL != "" && !isServiceURL(s.DecisionURL):
		return &ValidationError{"decision_url", "must be an http or https URL without query or fragment"}
	case strings.ContainsFunc(s.DecisionAPIKey, invalidHeaderChar):
		return &ValidationError{"decision_api_key", "must not contain control characters other than tab"}
	}

	return nil
}

func (s Settings) validateRSSAuth() error {
	switch {
	case strings.ContainsRune(s.RSSAuthUsername, ':'):
		return &ValidationError{"rss_auth_username", "must not contain a colon"}
	case strings.ContainsFunc(s.RSSAuthUsername, isASCIIControl):
		return &ValidationError{"rss_auth_username", "must not contain control characters"}
	case strings.ContainsFunc(s.RSSAuthPassword, isASCIIControl):
		return &ValidationError{"rss_auth_password", "must not contain control characters"}
	case s.RSSAuthPassword != "" && utf8.RuneCountInString(s.RSSAuthPassword) < 16:
		return &ValidationError{"rss_auth_password", "must be at least 16 characters"}
	}

	return nil
}

// rangeMessage describes an inclusive integer range for validation errors.
func rangeMessage(lo, hi int, unit string) string {
	return fmt.Sprintf("must be between %d and %d %s", lo, hi, unit)
}

func isServiceURL(raw string) bool {
	u, err := url.Parse(raw)

	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" &&
		u.RawQuery == "" && u.Fragment == ""
}

func invalidHeaderChar(r rune) bool {
	return r != '\t' && isASCIIControl(r)
}

func isASCIIControl(r rune) bool {
	return r < ' ' || r == 0x7f
}
