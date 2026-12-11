package sandbox_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/sandbox"
)

func TestUnblockMapsRequestAndResult(t *testing.T) {
	var got []model.UnblockRequest
	host := &fakeHost{unblock: func(_ context.Context, req model.UnblockRequest) (string, error) {
		got = append(got, req)

		return "<p>rendered</p>", nil
	}}
	code := `
		local html = ctx.http.unblock("https://example.test/a", { timeout = 1.5, proxy = "residential" })
		ctx.http.unblock("https://example.test/b")
		return { html = html }`
	result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
	if result.Err != nil {
		t.Fatal(result.Err)
	}

	if want := map[string]any{"html": "<p>rendered</p>"}; !reflect.DeepEqual(result.Value, want) {
		t.Errorf("value = %v, want %v", result.Value, want)
	}

	wantRequests := []model.UnblockRequest{
		{URL: "https://example.test/a", Proxy: "residential", Timeout: 1500 * time.Millisecond},
		{URL: "https://example.test/b"},
	}
	if !reflect.DeepEqual(got, wantRequests) {
		t.Errorf("requests = %+v, want %+v", got, wantRequests)
	}
}

func TestUnblockReturnsOrdinaryFailures(t *testing.T) {
	host := &fakeHost{unblock: func(context.Context, model.UnblockRequest) (string, error) {
		return "", errors.New("browserless not configured")
	}}
	code := `local html, err = ctx.http.unblock("https://example.test/") return { missing = html == nil, err = err }`
	result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
	want := map[string]any{"missing": true, "err": "browserless not configured"}
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
		t.Fatalf("Run = %+v, want value %v", result, want)
	}
}

func TestUnblockRejectsInvalidArguments(t *testing.T) {
	host := &fakeHost{unblock: func(context.Context, model.UnblockRequest) (string, error) {
		t.Error("host called with invalid arguments")

		return "", nil
	}}
	cases := map[string]string{
		`ctx.http.unblock()`:                         "bad argument",
		`ctx.http.unblock(1)`:                        "url must be a string",
		`ctx.http.unblock("u", "opts")`:              "options must be a table",
		`ctx.http.unblock("u", { timeout = 0 })`:     "timeout must be between 1 and 3600 seconds",
		`ctx.http.unblock("u", { timeout = "5" })`:   `invalid option "timeout"`,
		`ctx.http.unblock("u", { proxy = true })`:    `invalid option "proxy"`,
		`ctx.http.unblock("u", { proxy = "home" })`:  `proxy must be "residential" or "datacenter"`,
		`ctx.http.unblock("u", { headers = {} })`:    `unknown option "headers"`,
		`ctx.http.unblock("u", { [1] = "position"})`: `unknown option ""`,
	}
	for call, want := range cases {
		t.Run(call, func(t *testing.T) {
			assertError(t, sandbox.Run(t.Context(), call+" return {}", host, sandbox.DefaultLimits).Err, want)
		})
	}
}

func TestUnblockChargesVMMemory(t *testing.T) {
	lim := sandbox.DefaultLimits
	lim.Memory = 64 << 10
	host := &fakeHost{unblock: func(context.Context, model.UnblockRequest) (string, error) {
		return strings.Repeat("x", 200000), nil
	}}
	result := sandbox.Run(t.Context(), `ctx.http.unblock("https://example.test/") return {}`, host, lim)
	assertError(t, result.Err, "memory limit exceeded")
}

func TestUnblockDeadlineFailsRun(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	host := &fakeHost{unblock: func(context.Context, model.UnblockRequest) (string, error) {
		cancel()

		return "", context.Canceled
	}}
	code := `local html, err = ctx.http.unblock("https://example.test/") return { err = err }`
	assertError(t, sandbox.Run(ctx, code, host, sandbox.DefaultLimits).Err, "run deadline exceeded")
}
