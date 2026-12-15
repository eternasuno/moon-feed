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
		local html = ctx.http.unblock("https://example.test/a", {
			timeout = 1.5, proxy = "residential",
			wait_selector = { selector = "#content", visible = true, timeout = 2.5 },
			best_attempt = true,
		})
		ctx.http.unblock("https://example.test/b")
		ctx.http.unblock("https://example.test/c", { wait_selector = { selector = "main", visible = false } })
		ctx.http.unblock("https://example.test/d", { best_attempt = true })
		ctx.http.unblock("https://example.test/e", { navigation = { wait_until = "domcontentloaded", timeout = 60 } })
		ctx.http.unblock("https://example.test/f", { navigation = {} })
		ctx.http.unblock("https://example.test/g", { navigation = { wait_until = "networkidle2", timeout = 1.001 } })
		return { html = html }`
	result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
	if result.Err != nil {
		t.Fatal(result.Err)
	}

	if want := map[string]any{"html": "<p>rendered</p>"}; !reflect.DeepEqual(result.Value, want) {
		t.Errorf("value = %v, want %v", result.Value, want)
	}

	wantRequests := []model.UnblockRequest{
		{
			URL: "https://example.test/a", Proxy: "residential", Timeout: 1500 * time.Millisecond,
			WaitSelector: &model.WaitSelector{Selector: "#content", Visible: true, Timeout: 2500 * time.Millisecond},
			BestAttempt:  true,
		},
		{URL: "https://example.test/b"},
		{URL: "https://example.test/c", WaitSelector: &model.WaitSelector{Selector: "main"}},
		{URL: "https://example.test/d", BestAttempt: true},
		{URL: "https://example.test/e", Goto: &model.GotoOptions{WaitUntil: "domcontentloaded", Timeout: time.Minute}},
		{URL: "https://example.test/f", Goto: &model.GotoOptions{}},
		{URL: "https://example.test/g", Goto: &model.GotoOptions{WaitUntil: "networkidle2", Timeout: 1001 * time.Millisecond}},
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
		`ctx.http.unblock()`:                                                           "bad argument",
		`ctx.http.unblock(1)`:                                                          "url must be a string",
		`ctx.http.unblock("u", "opts")`:                                                "options must be a table",
		`ctx.http.unblock("u", { timeout = 0 })`:                                       "timeout must be between 1 and 3600 seconds",
		`ctx.http.unblock("u", { timeout = "5" })`:                                     `invalid option "timeout"`,
		`ctx.http.unblock("u", { proxy = true })`:                                      `invalid option "proxy"`,
		`ctx.http.unblock("u", { proxy = "home" })`:                                    `proxy must be "residential" or "datacenter"`,
		`ctx.http.unblock("u", { wait_selector = "x" })`:                               `invalid option "wait_selector"`,
		`ctx.http.unblock("u", { wait_selector = {} })`:                                `wait_selector.selector must be a nonempty string`,
		`ctx.http.unblock("u", { wait_selector = { selector = "" } })`:                 `wait_selector.selector must be a nonempty string`,
		`ctx.http.unblock("u", { wait_selector = { selector = 1 } })`:                  `invalid option "wait_selector.selector"`,
		`ctx.http.unblock("u", { wait_selector = { selector = "a", visible = 1 } })`:   `invalid option "wait_selector.visible"`,
		`ctx.http.unblock("u", { wait_selector = { selector = "a", timeout = "5" } })`: `invalid option "wait_selector.timeout"`,
		`ctx.http.unblock("u", { wait_selector = { selector = "a", timeout = 0 } })`:   `wait_selector.timeout must be between 1 and 3600 seconds`,
		`ctx.http.unblock("u", { wait_selector = { selector = "a", extra = 1 } })`:     `unknown option "wait_selector.extra"`,
		`ctx.http.unblock("u", { best_attempt = "yes" })`:                              `invalid option "best_attempt"`,
		`ctx.http.unblock("u", { navigation = "x" })`:                                  `invalid option "navigation"`,
		`ctx.http.unblock("u", { navigation = { wait_until = 1 } })`:                   `invalid option "navigation.wait_until"`,
		`ctx.http.unblock("u", { navigation = { wait_until = "idle" } })`:              `navigation.wait_until must be`,
		`ctx.http.unblock("u", { navigation = { timeout = "5" } })`:                    `invalid option "navigation.timeout"`,
		`ctx.http.unblock("u", { navigation = { timeout = 0 } })`:                      `navigation.timeout must be between 1 and 3600 seconds`,
		`ctx.http.unblock("u", { navigation = { referer = "x" } })`:                    `unknown option "navigation.referer"`,
		`ctx.http.unblock("u", { headers = {} })`:                                      `unknown option "headers"`,
		`ctx.http.unblock("u", { [1] = "position"})`:                                   `unknown option ""`,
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
