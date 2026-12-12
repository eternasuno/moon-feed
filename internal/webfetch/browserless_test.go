package webfetch_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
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
	cases := []struct {
		proxy, wantURL string
	}{
		{"", "https://chrome.example/unblock"},
		{"residential", "https://chrome.example/unblock?proxy=residential"},
		{"datacenter", "https://chrome.example/unblock?proxy=datacenter"},
	}
	for _, tc := range cases {
		t.Run(tc.wantURL, func(t *testing.T) {
			var seen *http.Request
			var payload map[string]any
			browserless := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				seen = req
				_ = json.NewDecoder(req.Body).Decode(&payload)
				header := http.Header{"Content-Type": {"application/json"}}

				return response(http.StatusOK, header, `{"content":"<p>月</p>","cookies":[],"screenshot":null,"browserWSEndpoint":null}`), nil
			})
			c := newClient(nil, browserless, browserlessSettings)
			got, err := c.Unblock(t.Context(), model.UnblockRequest{URL: "https://203.0.114.1/page", Proxy: tc.proxy})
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
			if !reflect.DeepEqual(payload, wantPayload) {
				t.Errorf("payload = %v, want %v", payload, wantPayload)
			}
		})
	}
}

func TestUnblockAppliesTimeout(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		timeout, parent, want time.Duration
	}{
		{name: "default", want: settings.FetchTimeout},
		{name: "explicit", timeout: 2 * time.Second, want: 2 * time.Second},
		{name: "earlier parent", timeout: 2 * time.Second, parent: time.Second, want: time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				if tc.parent > 0 {
					var cancel func()
					ctx, cancel = context.WithTimeout(ctx, tc.parent)
					defer cancel()
				}

				browserless := roundTripFunc(func(req *http.Request) (*http.Response, error) {
					checkRequestTimeout(t, req, tc.want)

					return response(http.StatusOK, nil, `{"content":""}`), nil
				})
				c := newClient(nil, browserless, browserlessSettings)
				req := model.UnblockRequest{URL: "https://203.0.114.1/", Timeout: tc.timeout}
				if _, err := c.Unblock(ctx, req); err != nil {
					t.Fatal(err)
				}
			})
		})
	}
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
