package settings

// Defaults returns the initial settings for the given Moonfeed version.
func Defaults(version string) Settings {
	return Settings{
		Global: Global{
			WorkerConcurrency:       2,
			MinFetchIntervalMin:     15,
			DefaultFetchIntervalMin: 60,
			DefaultRetention:        50,
		},
		Fetch: Fetch{
			UserAgent:    "Moonfeed/" + version,
			TimeoutSec:   30,
			MaxBodyBytes: 5 << 20,
		},
	}
}
