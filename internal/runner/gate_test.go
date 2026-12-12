package runner_test

import (
	"testing"

	"github.com/eternasuno/moon-feed/internal/runner"
)

func TestGateTryAcquireSharesSlotsWithAcquire(t *testing.T) {
	gate := runner.NewGate(1)
	if err := gate.Acquire(t.Context()); err != nil {
		t.Fatal(err)
	}

	if gate.TryAcquire() {
		t.Fatal("acquired a slot held by a trial")
	}

	gate.Release()
	if !gate.TryAcquire() {
		t.Fatal("could not acquire the released slot")
	}

	if gate.TryAcquire() {
		t.Fatal("acquired the same slot twice")
	}

	gate.Release()
}
