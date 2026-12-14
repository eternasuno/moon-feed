package runner

import "context"

// Gate bounds concurrent scheduled and trial runs.
type Gate struct {
	slots chan struct{}
}

// NewGate creates a gate with capacity for n runs.
func NewGate(n int) *Gate {
	return &Gate{slots: make(chan struct{}, n)}
}

// Acquire waits for a slot or cancellation.
func (g *Gate) Acquire(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case g.slots <- struct{}{}:
	}

	if err := ctx.Err(); err != nil {
		g.Release()

		return err
	}

	return nil
}

// TryAcquire takes a free slot without waiting.
func (g *Gate) TryAcquire() bool {
	select {
	case g.slots <- struct{}{}:
		return true
	default:
		return false
	}
}

// Release frees an acquired slot.
func (g *Gate) Release() {
	<-g.slots
}
