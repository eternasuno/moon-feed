// Package feed manages feed configuration, fetch state, and tracked items.
package feed

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
	"github.com/eternasuno/moon-feed/internal/store"
)

type Options struct {
	FetchIntervalMin *int `json:"fetch_interval_min"`
	MaxItems         *int `json:"max_items"`
}

type Input struct {
	Name    string         `json:"name"`
	Source  source.Source  `json:"source"`
	Channel source.Channel `json:"channel"`
	Options Options        `json:"options"`
}

type State struct {
	NextFetchAt   int64   `json:"next_fetch_at"`
	LastFetchAt   *int64  `json:"last_fetch_at"`
	LastSuccessAt *int64  `json:"last_success_at"`
	LastError     *string `json:"last_error"`
}

type Feed struct {
	ID string `json:"id"`
	Input
	State      State `json:"state"`
	HasFailed  bool  `json:"has_failed"`
	Processing int   `json:"processing"`
	CreatedAt  int64 `json:"created_at"`
	UpdatedAt  int64 `json:"updated_at"`
}

type Output struct {
	ID        string      `json:"id"`
	Status    item.Status `json:"status"`
	Item      item.Item   `json:"item"`
	Error     *string     `json:"error"`
	CreatedAt int64       `json:"created_at"`
	UpdatedAt int64       `json:"updated_at"`
}

type TrackedItem struct {
	ID         string  `json:"id"`
	Position   int     `json:"position"`
	Processing bool    `json:"processing"`
	Output     *Output `json:"output"`
}

type Due struct {
	FeedID      string
	Source      source.Source
	NextFetchAt int64
}

type Tracked struct {
	Key   string
	Entry source.Entry
}

type Repo struct {
	DB     *store.DB
	Clock  clock.Clock
	NewID  ids.NewID
	Jitter func(limit time.Duration) time.Duration // Returns a value in [0, max). Nil disables jitter.
}

func ValidateInput(in Input, g settings.Global) error {
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 200 {
		return apperr.Validation("name", "must contain 1 to 200 characters")
	}

	if err := source.Validate(in.Source); err != nil {
		return err
	}

	if minutes := in.Options.FetchIntervalMin; minutes != nil {
		if *minutes < g.MinFetchIntervalMin {
			return apperr.Validation("options.fetch_interval_min", "must meet the minimum fetch interval")
		}

		if *minutes > settings.MaxFetchIntervalMin {
			return apperr.Validation("options.fetch_interval_min", "exceeds the maximum supported fetch interval")
		}
	}

	if limit := in.Options.MaxItems; limit != nil && !validRetention(*limit) {
		return apperr.Validation("options.max_items", "must be between 1 and 500")
	}

	return validateChannel(in.Channel)
}

func validateChannel(channel source.Channel) error {
	if channel.Link != "" && !source.IsHTTPURL(channel.Link) {
		return apperr.Validation("channel.link", "must be an absolute http(s) URL")
	}

	if channel.Image != "" && !source.IsHTTPURL(channel.Image) {
		return apperr.Validation("channel.image", "must be an absolute http(s) URL")
	}

	return nil
}

func validRetention(limit int) bool {
	return limit >= 1 && limit <= 500
}

func EffectiveInterval(o Options, g settings.Global) time.Duration {
	minutes := g.DefaultFetchIntervalMin
	if o.FetchIntervalMin != nil {
		minutes = *o.FetchIntervalMin
	}

	return time.Duration(min(minutes, settings.MaxFetchIntervalMin)) * time.Minute
}

func EffectiveRetention(o Options, g settings.Global) int {
	if o.MaxItems != nil {
		return *o.MaxItems
	}

	return g.DefaultRetention
}

func (r *Repo) nextFetch(now time.Time, interval time.Duration) time.Time {
	maxJitter := min(interval/10, 5*time.Minute)
	if r.Jitter != nil && maxJitter > 0 {
		return now.Add(interval).Add(r.Jitter(maxJitter))
	}

	return now.Add(interval)
}
