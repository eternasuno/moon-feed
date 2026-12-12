package sandbox

import "testing"

func TestZoneReturnsCachedLocation(t *testing.T) {
	var run execution
	const zone = "Asia/Shanghai"
	first, err := run.zone(zone)
	if err != nil || first == nil {
		t.Fatalf("first zone(%q) = %v, %v, want a location", zone, first, err)
	}

	second, err := run.zone(zone)
	if err != nil || second != first {
		t.Fatalf("second zone(%q) = %p, %v, want cached location %p", zone, second, err, first)
	}
}
