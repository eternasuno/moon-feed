package settings

import "time"

// Bounds shared by the global defaults and the per-script overrides.
const (
	MinIntervalMin = 15
	MaxIntervalMin = 525600 // one year
	MinTimeoutSec  = 30
	MaxTimeoutSec  = 3600
	MinMemoryMiB   = 16
	MaxMemoryMiB   = 1024
	MinCacheMiB    = 1
	MaxCacheMiB    = 1024
)

// Fixed resource limits that are not user-configurable.
const (
	FetchTimeout       = 30 * time.Second // per HTTP request when ctx.http.fetch passes no timeout
	MinFetchTimeoutSec = 1                // timeout option bounds of ctx.http.fetch and ctx.http.unblock
	MaxFetchTimeoutSec = MaxTimeoutSec
	MaxBodyBytes       = 5 << 20 // per HTTP response body
	LLMCallRetention   = 30 * 24 * time.Hour
)

// MiB converts a mebibyte count to bytes.
func MiB(n int) int64 {
	return int64(n) << 20
}
