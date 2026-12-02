package settings_test

import (
	"errors"
	"testing"

	"github.com/eternasuno/moon-feed/internal/settings"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(*settings.Settings)
		field string
	}{
		{"concurrency below minimum", func(v *settings.Settings) { v.Concurrency = 0 }, "concurrency"},
		{"concurrency minimum", func(v *settings.Settings) { v.Concurrency = 1 }, ""},
		{"concurrency maximum", func(v *settings.Settings) { v.Concurrency = 8 }, ""},
		{"concurrency above maximum", func(v *settings.Settings) { v.Concurrency = 9 }, "concurrency"},
		{"min_interval_min below minimum", func(v *settings.Settings) { v.MinIntervalMin = 0 }, "min_interval_min"},
		{"min_interval_min minimum", func(v *settings.Settings) { v.MinIntervalMin = 1 }, ""},
		{"min_interval_min above maximum", func(v *settings.Settings) { v.MinIntervalMin = 525601 }, "min_interval_min"},
		{"default_interval_min maximum", func(v *settings.Settings) { v.MinIntervalMin, v.DefaultIntervalMin = 525600, 525600 }, ""},
		{"default_interval_min above maximum", func(v *settings.Settings) { v.DefaultIntervalMin = 525601 }, "default_interval_min"},
		{"default_interval_min below minimum", func(v *settings.Settings) { v.DefaultIntervalMin = 14 }, "default_interval_min"},
		{"default_interval_min minimum", func(v *settings.Settings) { v.DefaultIntervalMin = 15 }, ""},
		{"default_max_items below minimum", func(v *settings.Settings) { v.DefaultMaxItems = 0 }, "default_max_items"},
		{"default_max_items minimum", func(v *settings.Settings) { v.DefaultMaxItems = 1 }, ""},
		{"default_max_items maximum", func(v *settings.Settings) { v.DefaultMaxItems = 500 }, ""},
		{"default_max_items above maximum", func(v *settings.Settings) { v.DefaultMaxItems = 501 }, "default_max_items"},
		{"run_deadline_sec below minimum", func(v *settings.Settings) { v.RunDeadlineSec = 29 }, "run_deadline_sec"},
		{"run_deadline_sec minimum", func(v *settings.Settings) { v.RunDeadlineSec = 30 }, ""},
		{"run_deadline_sec maximum", func(v *settings.Settings) { v.RunDeadlineSec = 3600 }, ""},
		{"run_deadline_sec above maximum", func(v *settings.Settings) { v.RunDeadlineSec = 3601 }, "run_deadline_sec"},
		{"max_input_bytes below minimum", func(v *settings.Settings) { v.MaxInputBytes = (1 << 20) - 1 }, "max_input_bytes"},
		{"max_input_bytes minimum", func(v *settings.Settings) { v.MaxInputBytes = 1 << 20 }, ""},
		{"max_input_bytes maximum", func(v *settings.Settings) { v.MaxInputBytes = 256 << 20 }, ""},
		{"max_input_bytes above maximum", func(v *settings.Settings) { v.MaxInputBytes = (256 << 20) + 1 }, "max_input_bytes"},
		{"max_output_bytes below minimum", func(v *settings.Settings) { v.MaxOutputBytes = (1 << 20) - 1 }, "max_output_bytes"},
		{"max_output_bytes minimum", func(v *settings.Settings) { v.MaxOutputBytes = 1 << 20 }, ""},
		{"max_output_bytes maximum", func(v *settings.Settings) { v.MaxOutputBytes = 256 << 20 }, ""},
		{"max_output_bytes above maximum", func(v *settings.Settings) { v.MaxOutputBytes = (256 << 20) + 1 }, "max_output_bytes"},
		{"fetch_timeout_sec below minimum", func(v *settings.Settings) { v.FetchTimeoutSec = 0 }, "fetch_timeout_sec"},
		{"fetch_timeout_sec minimum", func(v *settings.Settings) { v.FetchTimeoutSec = 1 }, ""},
		{"fetch_timeout_sec maximum", func(v *settings.Settings) { v.FetchTimeoutSec = 300 }, ""},
		{"fetch_timeout_sec above maximum", func(v *settings.Settings) { v.FetchTimeoutSec = 301 }, "fetch_timeout_sec"},
		{"max_body_bytes below minimum", func(v *settings.Settings) { v.MaxBodyBytes = (64 << 10) - 1 }, "max_body_bytes"},
		{"max_body_bytes minimum", func(v *settings.Settings) { v.MaxBodyBytes = 64 << 10 }, ""},
		{"max_body_bytes maximum", func(v *settings.Settings) { v.MaxBodyBytes = 50 << 20 }, ""},
		{"max_body_bytes above maximum", func(v *settings.Settings) { v.MaxBodyBytes = (50 << 20) + 1 }, "max_body_bytes"},
		{"cache_max_entry_bytes below minimum", func(v *settings.Settings) { v.CacheMaxEntryBytes = 0 }, "cache_max_entry_bytes"},
		{"cache_max_entry_bytes minimum", func(v *settings.Settings) { v.CacheMaxEntryBytes = 1 }, ""},
		{"cache_max_entries below minimum", func(v *settings.Settings) { v.CacheMaxEntries = 0 }, "cache_max_entries"},
		{"cache_max_entries minimum", func(v *settings.Settings) { v.CacheMaxEntries = 1 }, ""},
		{"cache_max_total_bytes below minimum", func(v *settings.Settings) { v.CacheMaxTotalBytes = 0 }, "cache_max_total_bytes"},
		{"cache_max_total_bytes minimum", func(v *settings.Settings) { v.CacheMaxTotalBytes = 1 }, ""},
		{"default interval below configured minimum", func(v *settings.Settings) { v.MinIntervalMin = 61 }, "default_interval_min"},
		{"empty user agent", func(v *settings.Settings) { v.UserAgent = "" }, "user_agent"},
		{"whitespace user agent", func(v *settings.Settings) { v.UserAgent = " \t\n\u00a0" }, "user_agent"},
		{"user agent with newline", func(v *settings.Settings) { v.UserAgent = "Moonfeed\r\nother" }, "user_agent"},
		{"user agent with NUL", func(v *settings.Settings) { v.UserAgent = "Moonfeed\x00" }, "user_agent"},
		{"user agent with DEL", func(v *settings.Settings) { v.UserAgent = "Moonfeed\x7f" }, "user_agent"},
		{"user agent with tab", func(v *settings.Settings) { v.UserAgent = "Moonfeed\t1.0" }, ""},
		{"nonempty user agent", func(v *settings.Settings) { v.UserAgent = " custom " }, ""},
		{"first violation", func(v *settings.Settings) { *v = settings.Settings{} }, "concurrency"},
		{"browserless endpoint http", func(v *settings.Settings) { v.BrowserlessEndpoint = "http://chrome:3000" }, ""},
		{"browserless endpoint https path", func(v *settings.Settings) { v.BrowserlessEndpoint = "https://b.example/v2" }, ""},
		{"browserless endpoint relative", func(v *settings.Settings) { v.BrowserlessEndpoint = "chrome:3000" }, "browserless_endpoint"},
		{"browserless endpoint ftp", func(v *settings.Settings) { v.BrowserlessEndpoint = "ftp://b.example" }, "browserless_endpoint"},
		{"browserless endpoint query", func(v *settings.Settings) { v.BrowserlessEndpoint = "https://b.example?token=x" }, "browserless_endpoint"},
		{"browserless token", func(v *settings.Settings) { v.BrowserlessToken = "abc-123" }, ""},
		{"browserless token with newline", func(v *settings.Settings) { v.BrowserlessToken = "abc\n123" }, "browserless_token"},
		{"llm base url", func(v *settings.Settings) { v.LLMBaseURL = "https://api.example/v1" }, ""},
		{"llm base url relative", func(v *settings.Settings) { v.LLMBaseURL = "api/v1" }, "llm_base_url"},
		{"llm api key with newline", func(v *settings.Settings) { v.LLMAPIKey = "k\n" }, "llm_api_key"},
		{"llm_timeout_sec below minimum", func(v *settings.Settings) { v.LLMTimeoutSec = 4 }, "llm_timeout_sec"},
		{"llm_timeout_sec minimum", func(v *settings.Settings) { v.LLMTimeoutSec = 5 }, ""},
		{"llm_timeout_sec maximum", func(v *settings.Settings) { v.LLMTimeoutSec = 600 }, ""},
		{"llm_timeout_sec above maximum", func(v *settings.Settings) { v.LLMTimeoutSec = 601 }, "llm_timeout_sec"},
		{"llm cap below minimum", func(v *settings.Settings) { v.LLMMaxTokensCap, v.LLMDefaultMaxTokens = 0, 0 }, "llm_max_tokens_cap"},
		{"llm cap maximum", func(v *settings.Settings) { v.LLMMaxTokensCap = 65536 }, ""},
		{"llm cap above maximum", func(v *settings.Settings) { v.LLMMaxTokensCap = 65537 }, "llm_max_tokens_cap"},
		{"llm default equals cap", func(v *settings.Settings) { v.LLMDefaultMaxTokens = 8192 }, ""},
		{"llm default above cap", func(v *settings.Settings) { v.LLMDefaultMaxTokens = 8193 }, "llm_default_max_tokens"},
		{"llm default below minimum", func(v *settings.Settings) { v.LLMDefaultMaxTokens = 0 }, "llm_default_max_tokens"},
		{"llm daily limit unlimited", func(v *settings.Settings) { v.LLMDailyTokenLimit = 0 }, ""},
		{"llm daily limit negative", func(v *settings.Settings) { v.LLMDailyTokenLimit = -1 }, "llm_daily_token_limit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := settings.Defaults("test")
			tt.edit(&v)
			err := v.Validate()
			if tt.field != "" {
				assertValidationField(t, err, tt.field)

				return
			}

			if err != nil {
				t.Fatalf("Validate() = %v, want nil", err)
			}
		})
	}
}

func assertValidationField(t *testing.T, err error, field string) {
	t.Helper()
	var validation *settings.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("got error %v, want validation error for %q", err, field)
	}

	if validation.Field != field || validation.Message == "" {
		t.Fatalf("got error %+v, want validation error for %q with message", validation, field)
	}
}
