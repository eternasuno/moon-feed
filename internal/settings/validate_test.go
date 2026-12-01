package settings_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/settings"
)

func TestValidate(t *testing.T) {
	const maxIntervalMinutes = int(math.MaxInt64 / int64(time.Minute))

	tests := []struct {
		name  string
		edit  func(*settings.Settings)
		field string
	}{
		{"worker below minimum", func(v *settings.Settings) { v.Global.WorkerConcurrency = 0 }, "global.worker_concurrency"},
		{"worker minimum", func(v *settings.Settings) { v.Global.WorkerConcurrency = 1 }, ""},
		{"worker maximum", func(v *settings.Settings) { v.Global.WorkerConcurrency = 8 }, ""},
		{"worker above maximum", func(v *settings.Settings) { v.Global.WorkerConcurrency = 9 }, "global.worker_concurrency"},
		{"minimum interval below floor", func(v *settings.Settings) { v.Global.MinFetchIntervalMin = 14 }, "global.min_fetch_interval_min"},
		{"minimum interval at floor", func(v *settings.Settings) { v.Global.MinFetchIntervalMin = 15 }, ""},
		{"default interval below minimum", func(v *settings.Settings) { v.Global.DefaultFetchIntervalMin = 14 }, "global.default_fetch_interval_min"},
		{"default interval equals configured minimum", func(v *settings.Settings) {
			v.Global.MinFetchIntervalMin = 70
			v.Global.DefaultFetchIntervalMin = 70
		}, ""},
		{"default interval below configured minimum", func(v *settings.Settings) { v.Global.MinFetchIntervalMin = 61 }, "global.default_fetch_interval_min"},
		{"intervals at maximum", func(v *settings.Settings) {
			v.Global.MinFetchIntervalMin = maxIntervalMinutes
			v.Global.DefaultFetchIntervalMin = maxIntervalMinutes
		}, ""},
		{"minimum interval above maximum", func(v *settings.Settings) {
			v.Global.MinFetchIntervalMin = maxIntervalMinutes + 1
			v.Global.DefaultFetchIntervalMin = maxIntervalMinutes + 1
		}, "global.min_fetch_interval_min"},
		{"default interval above maximum", func(v *settings.Settings) {
			v.Global.DefaultFetchIntervalMin = maxIntervalMinutes + 1
		}, "global.default_fetch_interval_min"},
		{"retention below minimum", func(v *settings.Settings) { v.Global.DefaultRetention = 0 }, "global.default_retention"},
		{"retention minimum", func(v *settings.Settings) { v.Global.DefaultRetention = 1 }, ""},
		{"retention maximum", func(v *settings.Settings) { v.Global.DefaultRetention = 500 }, ""},
		{"retention above maximum", func(v *settings.Settings) { v.Global.DefaultRetention = 501 }, "global.default_retention"},
		{"empty user agent", func(v *settings.Settings) { v.Fetch.UserAgent = "" }, "fetch.user_agent"},
		{"whitespace user agent", func(v *settings.Settings) { v.Fetch.UserAgent = " \t\n\u00a0" }, "fetch.user_agent"},
		{"nonempty trimmed user agent", func(v *settings.Settings) { v.Fetch.UserAgent = " custom " }, ""},
		{"timeout below minimum", func(v *settings.Settings) { v.Fetch.TimeoutSec = 0 }, "fetch.timeout_sec"},
		{"timeout minimum", func(v *settings.Settings) { v.Fetch.TimeoutSec = 1 }, ""},
		{"timeout maximum", func(v *settings.Settings) { v.Fetch.TimeoutSec = 110 }, ""},
		{"timeout above maximum", func(v *settings.Settings) { v.Fetch.TimeoutSec = 111 }, "fetch.timeout_sec"},
		{"body below minimum", func(v *settings.Settings) { v.Fetch.MaxBodyBytes = (64 << 10) - 1 }, "fetch.max_body_bytes"},
		{"body minimum", func(v *settings.Settings) { v.Fetch.MaxBodyBytes = 64 << 10 }, ""},
		{"body maximum", func(v *settings.Settings) { v.Fetch.MaxBodyBytes = 20 << 20 }, ""},
		{"body above maximum", func(v *settings.Settings) { v.Fetch.MaxBodyBytes = (20 << 20) + 1 }, "fetch.max_body_bytes"},
		{"first violation", func(v *settings.Settings) { *v = settings.Settings{} }, "global.worker_concurrency"},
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
	var validation *apperr.Error
	if !errors.As(err, &validation) {
		t.Fatalf("got error %v, want validation error for %q", err, field)
	}

	if validation.Code != apperr.CodeValidation || validation.Field != field || validation.Message == "" {
		t.Fatalf("got error %+v, want validation error for %q with message", validation, field)
	}
}
