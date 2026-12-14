package webfetch_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/text/encoding/japanese"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/webfetch"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip sets Response.Request like a real transport.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := f(req)
	if res != nil {
		res.Request = req
	}

	return res, err
}

func response(status int, header http.Header, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}
}

func newClient(direct, browserless roundTripFunc, edit func(*settings.Settings)) *webfetch.Client {
	cfg := settings.Defaults("test")
	if edit != nil {
		edit(&cfg)
	}

	return &webfetch.Client{
		Direct: &http.Client{Transport: direct}, Browserless: &http.Client{Transport: browserless},
		Settings: cfg,
	}
}

func get(url string) model.FetchRequest {
	return model.FetchRequest{URL: url, Method: http.MethodGet}
}

func TestFetchDirect(t *testing.T) {
	var seen []string
	direct := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		seen = append(seen, strings.Join([]string{
			req.Method, req.URL.String(), req.Header.Get("User-Agent"), req.Header.Get("X-Key"), string(body),
		}, " "))
		if req.URL.Path == "/start" {
			return response(http.StatusTemporaryRedirect, http.Header{"Location": {"/final"}}, ""), nil
		}

		header := http.Header{"Content-Type": {"application/json"}, "X-Multi": {"a", "b"}}

		return response(http.StatusNotFound, header, `{"missing":true}`), nil
	})
	c := newClient(direct, nil, nil)
	got, err := c.Fetch(t.Context(), model.FetchRequest{
		URL: "https://example.test/start", Method: http.MethodPost, Body: "q=1",
		Headers: map[string]string{"X-Key": "k"},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := model.FetchResponse{
		Status: http.StatusNotFound, URL: "https://example.test/final", Body: `{"missing":true}`,
		Headers: map[string]string{"content-type": "application/json", "x-multi": "a, b"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Fetch() = %+v, want %+v", got, want)
	}

	wantSeen := []string{
		"POST https://example.test/start Moonfeed/test k q=1",
		"POST https://example.test/final Moonfeed/test k q=1",
	}
	if !reflect.DeepEqual(seen, wantSeen) {
		t.Errorf("requests = %q, want %q", seen, wantSeen)
	}
}

func TestFetchHeaderOverridesUserAgent(t *testing.T) {
	var agent string
	c := newClient(func(req *http.Request) (*http.Response, error) {
		agent = req.Header.Get("User-Agent")

		return response(http.StatusOK, nil, ""), nil
	}, nil, nil)
	req := get("https://example.test/")
	req.Headers = map[string]string{"user-agent": "Custom/1"}
	if _, err := c.Fetch(t.Context(), req); err != nil {
		t.Fatal(err)
	}

	if agent != "Custom/1" {
		t.Errorf("User-Agent = %q, want Custom/1", agent)
	}
}

func TestFetchDecodesTextualBodies(t *testing.T) {
	sjis, err := japanese.ShiftJIS.NewEncoder().String("日本語")
	if err != nil {
		t.Fatal(err)
	}

	meta := `<html><head><meta charset="shift_jis"></head><body>` + sjis + `</body></html>`
	decodedMeta := `<html><head><meta charset="shift_jis"></head><body>日本語</body></html>`
	cases := []struct {
		name, contentType, body, want string
	}{
		{"header charset", "text/plain; charset=Shift_JIS", sjis, "日本語"},
		{"html meta", "text/html", meta, decodedMeta},
		{"html meta without content type", "", meta, decodedMeta},
		{"utf-8 json", "application/json", `"日本語"`, `"日本語"`},
		{"binary untouched", "application/octet-stream", sjis, sjis},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newClient(func(*http.Request) (*http.Response, error) {
				header := make(http.Header)
				if tc.contentType != "" {
					header.Set("Content-Type", tc.contentType)
				}

				return response(http.StatusOK, header, tc.body), nil
			}, nil, nil)
			got, err := c.Fetch(t.Context(), get("https://example.test/"))
			if err != nil {
				t.Fatal(err)
			}

			if got.Body != tc.want {
				t.Errorf("body = %q, want %q", got.Body, tc.want)
			}
		})
	}
}

func TestFetchTimeout(t *testing.T) {
	testRequestTimeout(t, func(ctx context.Context, t *testing.T, timeout, want time.Duration) {
		c := newClient(func(req *http.Request) (*http.Response, error) {
			checkRequestTimeout(t, req, want)

			return response(http.StatusOK, nil, ""), nil
		}, nil, nil)
		req := get("https://example.test/")
		req.Timeout = timeout
		if _, err := c.Fetch(ctx, req); err != nil {
			t.Fatal(err)
		}
	})
}

func testRequestTimeout(t *testing.T, request func(context.Context, *testing.T, time.Duration, time.Duration)) {
	t.Helper()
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

				request(ctx, t, tc.timeout, tc.want)
			})
		})
	}
}

func checkRequestTimeout(t *testing.T, req *http.Request, want time.Duration) {
	t.Helper()
	deadline, ok := req.Context().Deadline()
	if remaining := time.Until(deadline); !ok || remaining != want {
		t.Errorf("remaining request deadline = %v, want %v", remaining, want)
	}
}

func TestFetchFailures(t *testing.T) {
	large := strings.Repeat("x", settings.MaxBodyBytes+1)
	cases := []struct {
		name, url string
		transport roundTripFunc
		want      string
	}{
		{"relative URL", "/path", nil, "absolute http or https URL"},
		{"other scheme", "ftp://example.test/", nil, "absolute http or https URL"},
		{"oversized body", "https://example.test/", func(*http.Request) (*http.Response, error) {
			return response(http.StatusOK, nil, large), nil
		}, fmt.Sprintf("response exceeds %d bytes", settings.MaxBodyBytes)},
		{"transport error hides credentials", "https://user:pw@example.test/", func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection refused")
		}, "request failed: connection refused"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newClient(tc.transport, nil, nil).Fetch(t.Context(), get(tc.url))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Fetch() error = %v, want %q", err, tc.want)
			}

			if strings.Contains(err.Error(), "pw") {
				t.Errorf("error %q exposes URL credentials", err)
			}
		})
	}
}
