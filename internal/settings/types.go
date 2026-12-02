// Package settings holds the global settings model and its service.
package settings

// Settings holds the scheduling, fetching, cache, Browserless and LLM configuration.
type Settings struct {
	Concurrency        int    `json:"concurrency"`
	MinIntervalMin     int    `json:"min_interval_min"`
	DefaultIntervalMin int    `json:"default_interval_min"`
	DefaultMaxItems    int    `json:"default_max_items"`
	RunDeadlineSec     int    `json:"run_deadline_sec"`
	MaxInputBytes      int    `json:"max_input_bytes"`
	MaxOutputBytes     int    `json:"max_output_bytes"`
	UserAgent          string `json:"user_agent"`
	FetchTimeoutSec    int    `json:"fetch_timeout_sec"`
	MaxBodyBytes       int64  `json:"max_body_bytes"`
	CacheMaxEntryBytes int    `json:"cache_max_entry_bytes"`
	CacheMaxEntries    int    `json:"cache_max_entries"`
	CacheMaxTotalBytes int    `json:"cache_max_total_bytes"`

	BrowserlessEndpoint string `json:"browserless_endpoint"`
	BrowserlessToken    string `json:"browserless_token"`

	LLMBaseURL          string `json:"llm_base_url"`
	LLMAPIKey           string `json:"llm_api_key"`
	LLMModel            string `json:"llm_model"`
	LLMTimeoutSec       int    `json:"llm_timeout_sec"`
	LLMDefaultMaxTokens int    `json:"llm_default_max_tokens"`
	LLMMaxTokensCap     int    `json:"llm_max_tokens_cap"`
	LLMDailyTokenLimit  int64  `json:"llm_daily_token_limit"`
}
