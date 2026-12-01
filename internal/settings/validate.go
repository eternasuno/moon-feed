package settings

import (
	"math"
	"strings"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
)

// MaxFetchIntervalMin is the largest whole-minute fetch interval that fits in a time.Duration.
const MaxFetchIntervalMin = int(math.MaxInt64 / int64(time.Minute))

// Validate returns the first settings validation error.
func (s Settings) Validate() error {
	switch {
	case s.Global.WorkerConcurrency < 1 || s.Global.WorkerConcurrency > 8:
		return apperr.Validation("global.worker_concurrency", "must be between 1 and 8")
	case s.Global.MinFetchIntervalMin < 15:
		return apperr.Validation("global.min_fetch_interval_min", "must be at least 15 minutes")
	case s.Global.MinFetchIntervalMin > MaxFetchIntervalMin:
		return apperr.Validation("global.min_fetch_interval_min", "exceeds the maximum supported fetch interval")
	case s.Global.DefaultFetchIntervalMin < s.Global.MinFetchIntervalMin:
		return apperr.Validation("global.default_fetch_interval_min", "must be at least the minimum fetch interval")
	case s.Global.DefaultFetchIntervalMin > MaxFetchIntervalMin:
		return apperr.Validation("global.default_fetch_interval_min", "exceeds the maximum supported fetch interval")
	case s.Global.DefaultRetention < 1 || s.Global.DefaultRetention > 500:
		return apperr.Validation("global.default_retention", "must be between 1 and 500")
	case strings.TrimSpace(s.Fetch.UserAgent) == "":
		return apperr.Validation("fetch.user_agent", "must not be empty")
	case s.Fetch.TimeoutSec < 1 || s.Fetch.TimeoutSec > 110:
		return apperr.Validation("fetch.timeout_sec", "must be between 1 and 110 seconds")
	case s.Fetch.MaxBodyBytes < 64<<10 || s.Fetch.MaxBodyBytes > 20<<20:
		return apperr.Validation("fetch.max_body_bytes", "must be between 64 KiB and 20 MiB")
	}

	return nil
}
