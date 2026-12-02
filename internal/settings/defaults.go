package settings

// Defaults returns the initial settings for the given Moonfeed version.
func Defaults(version string) Settings {
	return Settings{
		Concurrency:         2,
		MinIntervalMin:      15,
		DefaultIntervalMin:  60,
		DefaultMaxItems:     20,
		RunDeadlineSec:      600,
		MaxInputBytes:       32 << 20,
		MaxOutputBytes:      8 << 20,
		UserAgent:           "Moonfeed/" + version,
		FetchTimeoutSec:     30,
		MaxBodyBytes:        5 << 20,
		CacheMaxEntryBytes:  1 << 20,
		CacheMaxEntries:     10_000,
		CacheMaxTotalBytes:  100 << 20,
		LLMTimeoutSec:       120,
		LLMDefaultMaxTokens: 1024,
		LLMMaxTokensCap:     8192,
	}
}
