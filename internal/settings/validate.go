package settings

import (
	"fmt"
	"net/url"
	"strings"
)

// MaxIntervalMin is the maximum script interval in minutes (one year).
const MaxIntervalMin = 525600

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
	case s.MinIntervalMin < 1:
		return &ValidationError{"min_interval_min", "must be at least 1 minute"}
	case s.MinIntervalMin > MaxIntervalMin:
		return &ValidationError{"min_interval_min", fmt.Sprintf("must be at most %d minutes", MaxIntervalMin)}
	case s.DefaultIntervalMin > MaxIntervalMin:
		return &ValidationError{"default_interval_min", fmt.Sprintf("must be at most %d minutes", MaxIntervalMin)}
	case s.DefaultIntervalMin < s.MinIntervalMin:
		return &ValidationError{"default_interval_min", "must be at least the minimum interval"}
	case s.DefaultMaxItems < 1 || s.DefaultMaxItems > 500:
		return &ValidationError{"default_max_items", "must be between 1 and 500"}
	case s.RunDeadlineSec < 30 || s.RunDeadlineSec > 3600:
		return &ValidationError{"run_deadline_sec", "must be between 30 and 3600 seconds"}
	case s.MaxInputBytes < 1<<20 || s.MaxInputBytes > 256<<20:
		return &ValidationError{"max_input_bytes", "must be between 1 MiB and 256 MiB"}
	case s.MaxOutputBytes < 1<<20 || s.MaxOutputBytes > 256<<20:
		return &ValidationError{"max_output_bytes", "must be between 1 MiB and 256 MiB"}
	case strings.TrimSpace(s.UserAgent) == "":
		return &ValidationError{"user_agent", "must not be empty"}
	case strings.ContainsFunc(s.UserAgent, invalidHeaderChar):
		return &ValidationError{"user_agent", "must not contain control characters other than tab"}
	case s.FetchTimeoutSec < 1 || s.FetchTimeoutSec > 300:
		return &ValidationError{"fetch_timeout_sec", "must be between 1 and 300 seconds"}
	case s.MaxBodyBytes < 64<<10 || s.MaxBodyBytes > 50<<20:
		return &ValidationError{"max_body_bytes", "must be between 64 KiB and 50 MiB"}
	case s.CacheMaxEntryBytes <= 0:
		return &ValidationError{"cache_max_entry_bytes", "must be positive"}
	case s.CacheMaxEntries <= 0:
		return &ValidationError{"cache_max_entries", "must be positive"}
	case s.CacheMaxTotalBytes <= 0:
		return &ValidationError{"cache_max_total_bytes", "must be positive"}
	}

	if err := s.validateBrowserless(); err != nil {
		return err
	}

	return s.validateLLM()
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
	case s.LLMMaxTokensCap < 1 || s.LLMMaxTokensCap > 65536:
		return &ValidationError{"llm_max_tokens_cap", "must be between 1 and 65536"}
	case s.LLMDefaultMaxTokens < 1 || s.LLMDefaultMaxTokens > s.LLMMaxTokensCap:
		return &ValidationError{"llm_default_max_tokens", "must be between 1 and the token cap"}
	case s.LLMDailyTokenLimit < 0:
		return &ValidationError{"llm_daily_token_limit", "must not be negative"}
	}

	return nil
}

func isServiceURL(raw string) bool {
	u, err := url.Parse(raw)

	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" &&
		u.RawQuery == "" && u.Fragment == ""
}

func invalidHeaderChar(r rune) bool {
	return (r < ' ' && r != '\t') || r == 0x7f
}
