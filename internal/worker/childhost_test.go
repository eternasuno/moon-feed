package worker

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
)

func TestChildHostSleepUsesClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := clock.NewFake(time.Time{})
		host := &childHost{clock: fake}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		result := make(chan error, 1)
		go func() { result <- host.Sleep(ctx, 2*time.Second) }()
		synctest.Wait()

		fake.Advance(time.Second)
		synctest.Wait()
		select {
		case err := <-result:
			t.Fatalf("Sleep returned before the timer elapsed: %v", err)
		default:
		}

		fake.Advance(time.Second)
		synctest.Wait()
		select {
		case err := <-result:
			if err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatal("Sleep is still waiting after the timer elapsed")
		}
	})
}

func TestChildHostSleepRespectsCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := clock.NewFake(time.Time{})
		host := &childHost{clock: fake}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		result := make(chan error, 1)
		go func() { result <- host.Sleep(ctx, time.Second) }()
		synctest.Wait()

		cancel()
		synctest.Wait()
		select {
		case err := <-result:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("Sleep error = %v, want context.Canceled", err)
			}
		default:
			fake.Advance(time.Second)
			t.Fatal("Sleep is still waiting after cancellation")
		}
	})
}
