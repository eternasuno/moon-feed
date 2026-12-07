package worker

import "runtime/metrics"

const (
	softMemoryOverhead = 64 << 20
	killMemoryOverhead = 128 << 20
)

// memoryThresholds returns the Go soft memory limit and the watchdog kill threshold for a run
// with the given VM memory limit. Calibration budgets one VM limit each for the Lua heap
// and result encoding, plus about 100 MiB of fixed host overhead for 5 MiB inputs.
func memoryThresholds(vm uint64) (soft, kill uint64) {
	return 2*vm + softMemoryOverhead, 2*vm + killMemoryOverhead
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
