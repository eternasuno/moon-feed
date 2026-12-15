package webfetch_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/netguard"
	"github.com/eternasuno/moon-feed/internal/settings"
)

func browserlessSettings(v *settings.Settings) {
	v.BrowserlessEndpoint = "https://chrome.example/"
	v.BrowserlessToken = "secret-token"
}

func TestUnblock(t *testing.T) {
	const endpoint = "https://chrome.example/unblock"
	cases := []struct {
		name, wantURL string
		req           model.UnblockRequest
		wantOptions   map[string]any
	}{
		{name: "defaults", wantURL: endpoint},
		{
			name: "selector only", wantURL: endpoint,
			req:         model.UnblockRequest{WaitSelector: &model.WaitSelector{Selector: "#content"}},
			wantOptions: map[string]any{"waitForSelector": map[string]any{"selector": "#content"}},
		},
		{
			name: "visible with timeout", wantURL: endpoint,
			req: model.UnblockRequest{
				WaitSelector: &model.WaitSelector{Selector: "#content", Visible: true, Timeout: 2500 * time.Millisecond},
				BestAttempt:  true,
			},
			wantOptions: map[string]any{
				"waitForSelector": map[string]any{"selector": "#content", "visible": true, "timeout": 2500.0},
				"bestAttempt":     true,
			},
		},
		{
			name: "goto options", wantURL: endpoint,
			req:         model.UnblockRequest{Goto: &model.GotoOptions{WaitUntil: "domcontentloaded", Timeout: 60 * time.Second}},
			wantOptions: map[string]any{"gotoOptions": map[string]any{"waitUntil": "domcontentloaded", "timeout": 60000.0}},
		},
		{
			name: "goto timeout only", wantURL: endpoint,
			req:         model.UnblockRequest{Goto: &model.GotoOptions{Timeout: 1500 * time.Millisecond}},
			wantOptions: map[string]any{"gotoOptions": map[string]any{"timeout": 1500.0}},
		},
		{
			name: "goto wait until only", wantURL: endpoint,
			req:         model.UnblockRequest{Goto: &model.GotoOptions{WaitUntil: "load"}},
			wantOptions: map[string]any{"gotoOptions": map[string]any{"waitUntil": "load"}},
		},
		{name: "empty goto omitted", wantURL: endpoint, req: model.UnblockRequest{Goto: &model.GotoOptions{}}},
		{
			name: "best attempt alone", wantURL: endpoint,
			req: model.UnblockRequest{BestAttempt: true}, wantOptions: map[string]any{"bestAttempt": true},
		},
		{name: "residential", wantURL: endpoint + "?proxy=residential", req: model.UnblockRequest{Proxy: "residential"}},
		{name: "datacenter", wantURL: endpoint + "?proxy=datacenter", req: model.UnblockRequest{Proxy: "datacenter"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var seen *http.Request
			var payload map[string]any
			browserless := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				seen = req
				_ = json.NewDecoder(req.Body).Decode(&payload)
				header := http.Header{"Content-Type": {"application/json"}}

				return response(http.StatusOK, header, `{"content":"<p>月</p>","cookies":[],"screenshot":null,"browserWSEndpoint":null}`), nil
			})
			c := newClient(nil, browserless, browserlessSettings)
			tc.req.URL = "https://203.0.114.1/page"
			got, err := c.Unblock(t.Context(), tc.req)
			if err != nil {
				t.Fatal(err)
			}

			if got != "<p>月</p>" {
				t.Errorf("Unblock() = %q", got)
			}

			if seen.Method != http.MethodPost || seen.URL.String() != tc.wantURL ||
				seen.Header.Get("Authorization") != "Bearer secret-token" {
				t.Errorf("browserless request = %s %s auth %q", seen.Method, seen.URL, seen.Header.Get("Authorization"))
			}

			wantPayload := map[string]any{
				"url": "https://203.0.114.1/page", "content": true, "cookies": false,
				"screenshot": false, "browserWSEndpoint": false,
			}
			for key, value := range tc.wantOptions {
				wantPayload[key] = value
			}

			if !reflect.DeepEqual(payload, wantPayload) {
				t.Errorf("payload = %v, want %v", payload, wantPayload)
			}
		})
	}
}

func TestUnblockAppliesTimeout(t *testing.T) {
	testRequestTimeout(t, func(ctx context.Context, t *testing.T, timeout, want time.Duration) {
		browserless := roundTripFunc(func(req *http.Request) (*http.Response, error) {
			checkRequestTimeout(t, req, want)

			return response(http.StatusOK, nil, `{"content":""}`), nil
		})
		c := newClient(nil, browserless, browserlessSettings)
		req := model.UnblockRequest{URL: "https://203.0.114.1/", Timeout: timeout}
		if _, err := c.Unblock(ctx, req); err != nil {
			t.Fatal(err)
		}
	})
}

func TestUnblockFailures(t *testing.T) {
	replying := func(status int, body string) roundTripFunc {
		return func(*http.Request) (*http.Response, error) {
			return response(status, nil, body), nil
		}
	}
	unauthorized := replying(http.StatusUnauthorized, "bad token")
	cases := []struct {
		name, url string
		edit      func(*settings.Settings)
		reply     roundTripFunc
		want      string
	}{
		{"relative URL", "/page", browserlessSettings, unauthorized, "absolute http or https URL"},
		{"not configured", "https://203.0.114.1/", nil, unauthorized, "browserless not configured"},
		{"private target", "http://127.0.0.1/", browserlessSettings, unauthorized, netguard.ErrForbiddenAddress.Error()},
		{"service error", "https://203.0.114.1/", browserlessSettings, unauthorized, "browserless returned HTTP 401"},
		{"invalid JSON", "https://203.0.114.1/", browserlessSettings, replying(http.StatusOK, "<html>"), "browserless returned an invalid response"},
		{"no content", "https://203.0.114.1/", browserlessSettings, replying(http.StatusOK, `{"content":null}`), "browserless returned no content"},
		{"oversized body", "https://203.0.114.1/", browserlessSettings, replying(http.StatusOK, strings.Repeat("x", settings.MaxBodyBytes+1)), "response exceeds"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newClient(nil, tc.reply, tc.edit).Unblock(t.Context(), model.UnblockRequest{URL: tc.url})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Unblock() error = %v, want %q", err, tc.want)
			}
		})
	}
}
