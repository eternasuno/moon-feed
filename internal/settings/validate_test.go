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
		{"default_interval_min below minimum", func(v *settings.Settings) { v.DefaultIntervalMin = 14 }, "default_interval_min"},
		{"default_interval_min minimum", func(v *settings.Settings) { v.DefaultIntervalMin = 15 }, ""},
		{"default_interval_min maximum", func(v *settings.Settings) { v.DefaultIntervalMin = 525600 }, ""},
		{"default_interval_min above maximum", func(v *settings.Settings) { v.DefaultIntervalMin = 525601 }, "default_interval_min"},
		{"default_max_items below minimum", func(v *settings.Settings) { v.DefaultMaxItems = 0 }, "default_max_items"},
		{"default_max_items minimum", func(v *settings.Settings) { v.DefaultMaxItems = 1 }, ""},
		{"default_max_items maximum", func(v *settings.Settings) { v.DefaultMaxItems = 500 }, ""},
		{"default_max_items above maximum", func(v *settings.Settings) { v.DefaultMaxItems = 501 }, "default_max_items"},
		{"default_timeout_sec below minimum", func(v *settings.Settings) { v.DefaultTimeoutSec = 29 }, "default_timeout_sec"},
		{"default_timeout_sec minimum", func(v *settings.Settings) { v.DefaultTimeoutSec = 30 }, ""},
		{"default_timeout_sec maximum", func(v *settings.Settings) { v.DefaultTimeoutSec = 3600 }, ""},
		{"default_timeout_sec above maximum", func(v *settings.Settings) { v.DefaultTimeoutSec = 3601 }, "default_timeout_sec"},
		{"default_memory_mib below minimum", func(v *settings.Settings) { v.DefaultMemoryMiB = 15 }, "default_memory_mib"},
		{"default_memory_mib minimum", func(v *settings.Settings) { v.DefaultMemoryMiB = 16 }, ""},
		{"default_memory_mib maximum", func(v *settings.Settings) { v.DefaultMemoryMiB = 1024 }, ""},
		{"default_memory_mib above maximum", func(v *settings.Settings) { v.DefaultMemoryMiB = 1025 }, "default_memory_mib"},
		{"default_cache_mib below minimum", func(v *settings.Settings) { v.DefaultCacheMiB = 0 }, "default_cache_mib"},
		{"default_cache_mib minimum", func(v *settings.Settings) { v.DefaultCacheMiB = 1 }, ""},
		{"default_cache_mib maximum", func(v *settings.Settings) { v.DefaultCacheMiB = 1024 }, ""},
		{"default_cache_mib above maximum", func(v *settings.Settings) { v.DefaultCacheMiB = 1025 }, "default_cache_mib"},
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
