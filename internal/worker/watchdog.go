package worker

import "runtime/metrics"

const (
	softMemoryMargin = 64 << 20
	minKillMargin    = 32 << 20
	killMarginRatio  = 4
)

// memoryThresholds returns the Go soft memory limit and the watchdog kill threshold for a run
// with the given VM memory limit. The margins are provisional until calibration (issue #1, B4).
func memoryThresholds(vm uint64) (soft, kill uint64) {
	soft = vm + softMemoryMargin
	kill = soft + max(minKillMargin, soft/killMarginRatio)

	return soft, kill
}

// watchdog decides when sustained memory use exceeds the kill threshold.
type watchdog struct {
	kill uint64
	over int
}

func newWatchdog(kill uint64) *watchdog {
	return &watchdog{kill: kill}
}

// observe records one sample of mapped, unreleased Go memory and reports whether the run must stop:
// two consecutive samples strictly above the threshold.
func (w *watchdog) observe(inUse uint64) bool {
	if inUse <= w.kill {
		w.over = 0

		return false
	}

	w.over++

	return w.over >= 2
}

// memoryInUse reads /memory/classes/total:bytes minus /memory/classes/heap/released:bytes.
func memoryInUse() uint64 {
	samples := []metrics.Sample{
		{Name: "/memory/classes/total:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
	}
	metrics.Read(samples)
	for _, sample := range samples {
		if sample.Value.Kind() == metrics.KindBad {
			return 0
		}
	}

	return samples[0].Value.Uint64() - samples[1].Value.Uint64()
}
