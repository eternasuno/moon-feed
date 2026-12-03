package settings

// Defaults returns the initial settings for the given Moonfeed version.
func Defaults(version string) Settings {
	return Settings{
		Concurrency:        2,
		DefaultIntervalMin: 60,
		DefaultMaxItems:    20,
		DefaultTimeoutSec:  600,
		DefaultMemoryMiB:   128,
		DefaultCacheMiB:    100,
		UserAgent:          "Moonfeed/" + version,
		LLMTimeoutSec:      120,
	}
}
