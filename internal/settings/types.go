// Package settings holds the global settings model and its service.
package settings

// Global holds scheduling and worker settings.
type Global struct {
	WorkerConcurrency       int `json:"worker_concurrency"`
	MinFetchIntervalMin     int `json:"min_fetch_interval_min"`
	DefaultFetchIntervalMin int `json:"default_fetch_interval_min"`
	DefaultRetention        int `json:"default_retention"`
}

// Fetch holds HTTP settings for upstream reads.
type Fetch struct {
	UserAgent    string `json:"user_agent"`
	TimeoutSec   int    `json:"timeout_sec"`
	MaxBodyBytes int64  `json:"max_body_bytes"`
}

// Settings is the value of the single settings row.
type Settings struct {
	Global Global `json:"global"`
	Fetch  Fetch  `json:"fetch"`
}
