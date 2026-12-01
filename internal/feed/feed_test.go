package feed

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
)

func repoTestInput() Input {
	return Input{
		Name:   "Feed",
		Source: source.Source{Kind: source.KindRSSURL, Value: "https://example.com/feed"},
	}
}

func repoTestSettings() settings.Global {
	return settings.Global{MinFetchIntervalMin: 15, DefaultFetchIntervalMin: 60, DefaultRetention: 50}
}

const maxIntervalMinutes = int(math.MaxInt64 / int64(time.Minute))

func TestValidateInput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Input)
		field  string
	}{
		{name: "defaults and empty title"},
		{name: "whitespace only", change: func(in *Input) { in.Name = " \t\n" }, field: "name"},
		{name: "trimmed name at limit", change: func(in *Input) { in.Name = " " + strings.Repeat("月", 200) + " " }},
		{name: "name over limit", change: func(in *Input) { in.Name = strings.Repeat("a", 201) }, field: "name"},
		{name: "source kind", change: func(in *Input) { in.Source.Kind = "other" }, field: "source.kind"},
		{name: "source value", change: func(in *Input) { in.Source.Value = "/feed" }, field: "source.value"},
		{name: "interval below minimum", change: func(in *Input) { in.Options.FetchIntervalMin = new(14) }, field: "options.fetch_interval_min"},
		{name: "minimum interval", change: func(in *Input) { in.Options.FetchIntervalMin = new(15) }},
		{name: "maximum interval", change: func(in *Input) { in.Options.FetchIntervalMin = new(maxIntervalMinutes) }},
		{name: "interval above maximum", change: func(in *Input) { in.Options.FetchIntervalMin = new(maxIntervalMinutes + 1) }, field: "options.fetch_interval_min"},
		{name: "zero items", change: func(in *Input) { in.Options.MaxItems = new(0) }, field: "options.max_items"},
		{name: "minimum items", change: func(in *Input) { in.Options.MaxItems = new(1) }},
		{name: "maximum items", change: func(in *Input) { in.Options.MaxItems = new(500) }},
		{name: "too many items", change: func(in *Input) { in.Options.MaxItems = new(501) }, field: "options.max_items"},
		{name: "relative link", change: func(in *Input) { in.Channel.Link = "/page" }, field: "channel.link"},
		{name: "non-HTTP image", change: func(in *Input) { in.Channel.Image = "ftp://example.com/image" }, field: "channel.image"},
		{name: "absolute channel URLs", change: func(in *Input) {
			in.Channel.Link = "https://example.com/"
			in.Channel.Image = "http://example.com/image"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := repoTestInput()
			if tc.change != nil {
				tc.change(&in)
			}

			err := ValidateInput(in, repoTestSettings())
			if tc.field == "" {
				if err != nil {
					t.Fatalf("ValidateInput: %v", err)
				}

				return
			}

			var applicationError *apperr.Error
			if !errors.As(err, &applicationError) {
				t.Fatalf("ValidateInput error = %v, want validation error for %s", err, tc.field)
			}

			if applicationError.Code != apperr.CodeValidation || applicationError.Field != tc.field {
				t.Errorf("ValidateInput error = %+v, want validation error for %s", applicationError, tc.field)
			}
		})
	}
}

func TestEffectiveFeedOptions(t *testing.T) {
	g := repoTestSettings()
	for _, tc := range []struct {
		name      string
		options   Options
		interval  time.Duration
		retention int
	}{
		{name: "defaults", interval: time.Hour, retention: 50},
		{name: "overrides", options: Options{FetchIntervalMin: new(20), MaxItems: new(4)}, interval: 20 * time.Minute, retention: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := EffectiveInterval(tc.options, g); got != tc.interval {
				t.Errorf("EffectiveInterval = %v, want %v", got, tc.interval)
			}

			if got := EffectiveRetention(tc.options, g); got != tc.retention {
				t.Errorf("EffectiveRetention = %d, want %d", got, tc.retention)
			}
		})
	}
}

func TestEffectiveIntervalClampsLegacyValues(t *testing.T) {
	g := repoTestSettings()
	g.DefaultFetchIntervalMin = maxIntervalMinutes + 1
	want := time.Duration(maxIntervalMinutes) * time.Minute
	if got := EffectiveInterval(Options{}, g); got != want {
		t.Errorf("EffectiveInterval with oversized default = %v, want %v", got, want)
	}

	g.DefaultFetchIntervalMin = 60
	if got := EffectiveInterval(Options{FetchIntervalMin: new(maxIntervalMinutes + 1)}, g); got != want {
		t.Errorf("EffectiveInterval with oversized override = %v, want %v", got, want)
	}
}

func TestNextFetchJitter(t *testing.T) {
	now := time.UnixMilli(10_000)
	for _, tc := range []struct {
		interval time.Duration
		limit    time.Duration
	}{
		{20 * time.Minute, 2 * time.Minute},
		{time.Hour, 5 * time.Minute},
		{time.Duration(maxIntervalMinutes) * time.Minute, 5 * time.Minute},
	} {
		t.Run(tc.interval.String(), func(t *testing.T) {
			r := Repo{Jitter: func(limit time.Duration) time.Duration {
				if limit != tc.limit {
					t.Errorf("jitter limit = %v, want %v", limit, tc.limit)
				}

				return tc.limit - time.Second
			}}
			if got, want := r.nextFetch(now, tc.interval), now.Add(tc.interval).Add(tc.limit-time.Second); !got.Equal(want) {
				t.Errorf("nextFetch = %v, want %v", got, want)
			}
		})
	}

	r := Repo{}
	if got := r.nextFetch(now, time.Hour); !got.Equal(now.Add(time.Hour)) {
		t.Errorf("nextFetch without jitter = %v, want %v", got, now.Add(time.Hour))
	}
}
