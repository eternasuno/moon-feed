// Package settings holds the global settings model and its service.
package settings

// Settings holds the scheduling defaults, per-script limit defaults, fetching, Browserless and LLM configuration.
type Settings struct {
	Concurrency        int `json:"concurrency"`
	DefaultIntervalMin int `json:"default_interval_min"`
	DefaultMaxItems    int `json:"default_max_items"`
	DefaultTimeoutSec  int `json:"default_timeout_sec"`
	DefaultMemoryMiB   int `json:"default_memory_mib"`
	DefaultCacheMiB    int `json:"default_cache_mib"`

	UserAgent string `json:"user_agent"`

	BrowserlessEndpoint string `json:"browserless_endpoint"`
	BrowserlessToken    string `json:"browserless_token"`

	LLMBaseURL         string `json:"llm_base_url"`
	LLMAPIKey          string `json:"llm_api_key"`
	LLMModel           string `json:"llm_model"`
	LLMTimeoutSec      int    `json:"llm_timeout_sec"`
	LLMDailyTokenLimit int64  `json:"llm_daily_token_limit"`

	DecisionURL    string `json:"decision_url"`
	DecisionAPIKey string `json:"decision_api_key"`
	DecisionModel  string `json:"decision_model"`

	RSSAuthUsername string `json:"rss_auth_username"`
	RSSAuthPassword string `json:"rss_auth_password"`
}
