package sandbox_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/sandbox"
)

func TestSleepAcceptsNumbers(t *testing.T) {
	for _, tc := range []struct {
		seconds string
		want    []time.Duration
	}{
		{"0", nil},
		{"0.5", []time.Duration{500 * time.Millisecond}},
		{"60", []time.Duration{60 * time.Second}},
		{"2", []time.Duration{2 * time.Second}},
		{`0.5, "ignored"`, []time.Duration{500 * time.Millisecond}},
	} {
		t.Run(tc.seconds, func(t *testing.T) {
			host := &fakeHost{}
			code := `assert(select("#", ctx.sleep(` + tc.seconds + `)) == 0); return {}`
			result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
			if result.Err != nil {
				t.Fatal(result.Err)
			}

			if !slices.Equal(host.sleeps, tc.want) {
				t.Fatalf("sleep durations = %v, want %v", host.sleeps, tc.want)
			}
		})
	}
}

func TestSleepRejectsInvalidArguments(t *testing.T) {
	const number = "ctx.sleep: seconds must be a number"
	const bounds = "ctx.sleep: seconds must be between 0 and 60"
	for _, tc := range []struct{ args, want string }{
		{`"1"`, number},
		{"nil", number},
		{"", number},
		{"{}", number},
		{"-1", bounds},
		{"60.001", bounds},
		{"0/0", bounds},
	} {
		t.Run(tc.args, func(t *testing.T) {
			host := &fakeHost{}
			result := sandbox.Run(t.Context(), `ctx.sleep(`+tc.args+`); return {}`, host, sandbox.DefaultLimits)
			if want := "script:1: " + tc.want; result.Err == nil || result.Err.Error() != want {
				t.Fatalf("error = %v, want %q", result.Err, want)
			}

			if len(host.sleeps) != 0 {
				t.Fatalf("unexpected host sleep calls: %v", host.sleeps)
			}
		})
	}
}

func TestSleepExceedsDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	host := &fakeHost{}
	result := sandbox.Run(ctx, `ctx.sleep(30); return {}`, host, sandbox.DefaultLimits)
	assertError(t, result.Err, "ctx.sleep: exceeds the run deadline")
	if len(host.sleeps) != 0 {
		t.Fatalf("unexpected host sleep calls: %v", host.sleeps)
	}
}

func TestSleepCanceledDuringRun(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	host := &fakeHost{sleep: func() error {
		cancel()

		return context.Canceled
	}}
	result := sandbox.Run(ctx, `ctx.sleep(1); return {}`, host, sandbox.DefaultLimits)
	assertError(t, result.Err, "run deadline exceeded")
	if !errors.Is(result.Err, context.Canceled) || !slices.Equal(host.sleeps, []time.Duration{time.Second}) {
		t.Fatalf("error = %v, sleep durations = %v", result.Err, host.sleeps)
	}
}
