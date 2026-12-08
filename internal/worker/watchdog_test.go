package worker

import "testing"

func TestMemoryThresholds(t *testing.T) {
	const mib = 1 << 20
	cases := []struct {
		name           string
		vm, soft, kill uint64
	}{
		{"16 MiB", 16 * mib, 96 * mib, 160 * mib},
		{"128 MiB", 128 * mib, 320 * mib, 384 * mib},
		{"1024 MiB", 1024 * mib, 2112 * mib, 2176 * mib},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			soft, kill := memoryThresholds(tc.vm)
			if soft != tc.soft || kill != tc.kill {
				t.Fatalf("memoryThresholds(%d) = (%d, %d), want (%d, %d)", tc.vm, soft, kill, tc.soft, tc.kill)
			}
		})
	}
}

func TestWatchdogObserve(t *testing.T) {
	const kill = 100
	cases := []struct {
		name    string
		samples []uint64
		stop    []bool
	}{
		{"single spike", []uint64{kill + 1}, []bool{false}},
		{"two over", []uint64{kill + 1, kill + 1}, []bool{false, true}},
		{"equal resets", []uint64{kill + 1, kill, kill + 1}, []bool{false, false, false}},
		{"below resets", []uint64{kill + 1, kill - 1, kill + 1, kill + 1}, []bool{false, false, false, true}},
		{"always equal", []uint64{kill, kill, kill}, []bool{false, false, false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := watchdog{kill: kill}
			for i, inUse := range tc.samples {
				if got := w.observe(inUse); got != tc.stop[i] {
					t.Fatalf("sample %d (%d bytes): observe = %t, want %t", i+1, inUse, got, tc.stop[i])
				}
			}
		})
	}
}

func TestMemoryInUse(t *testing.T) {
	if got := memoryInUse(); got == 0 {
		t.Fatal("memoryInUse returned 0, want a positive value")
	}
}
