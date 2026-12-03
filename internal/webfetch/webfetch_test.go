package webfetch_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/japanese"

	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/netguard"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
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
	if header == nil {
		header = http.Header{}
	}

	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}
}

func newClient(t *testing.T, direct, browserless roundTripFunc, edit func(*settings.Settings)) *webfetch.Client {
	t.Helper()
	db, err := store.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })
	svc, err := settings.Load(t.Context(), db, ids.Sequence(), "test")
	if err != nil {
		t.Fatal(err)
	}

	cfg := svc.Get()
	if edit != nil {
		edit(&cfg)
	}

	if err := svc.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	return &webfetch.Client{
		Direct: &http.Client{Transport: direct}, Browserless: &http.Client{Transport: browserless},
		Settings: svc,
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
	c := newClient(t, direct, nil, nil)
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
	c := newClient(t, func(req *http.Request) (*http.Response, error) {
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
	cases := []struct {
		name, contentType, body, want string
	}{
		{"header charset", "text/plain; charset=Shift_JIS", sjis, "日本語"},
		{"html meta", "text/html", meta, `<html><head><meta charset="shift_jis"></head><body>日本語</body></html>`},
		{"utf-8 json", "application/json", `"日本語"`, `"日本語"`},
		{"binary untouched", "application/octet-stream", sjis, sjis},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newClient(t, func(*http.Request) (*http.Response, error) {
				return response(http.StatusOK, http.Header{"Content-Type": {tc.contentType}}, tc.body), nil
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
	var remaining time.Duration
	c := newClient(t, func(req *http.Request) (*http.Response, error) {
		deadline, _ := req.Context().Deadline()
		remaining = time.Until(deadline)

		return response(http.StatusOK, nil, ""), nil
	}, nil, nil)
	req := get("https://example.test/")
	req.Timeout = 2 * time.Second
	if _, err := c.Fetch(t.Context(), req); err != nil {
		t.Fatal(err)
	}

	if remaining <= 0 || remaining > 2*time.Second {
		t.Errorf("remaining time = %v, want within the 2s option", remaining)
	}

	if _, err := c.Fetch(t.Context(), get("https://example.test/")); err != nil {
		t.Fatal(err)
	}

	if remaining <= 2*time.Second || remaining > settings.FetchTimeout {
		t.Errorf("default remaining time = %v, want within %s", remaining, settings.FetchTimeout)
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
			_, err := newClient(t, tc.transport, nil, nil).Fetch(t.Context(), get(tc.url))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Fetch() error = %v, want %q", err, tc.want)
			}

			if strings.Contains(err.Error(), "pw") {
				t.Errorf("error %q exposes URL credentials", err)
			}
		})
	}
}

func browserlessSettings(v *settings.Settings) {
	v.BrowserlessEndpoint = "https://chrome.example/"
	v.BrowserlessToken = "secret-token"
}

func TestFetchBrowserless(t *testing.T) {
	var seen *http.Request
	var payload map[string]any
	browserless := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		seen = req
		_ = json.NewDecoder(req.Body).Decode(&payload)
		header := http.Header{
			"Content-Type":    {"text/html; charset=utf-8"},
			"X-Response-Code": {"404"}, "X-Response-Url": {"https://example.test/final"},
		}

		return response(http.StatusOK, header, "<p>rendered</p>"), nil
	})
	c := newClient(t, nil, browserless, browserlessSettings)
	req := get("https://203.0.114.1/page")
	req.Browser = true
	req.Headers = map[string]string{"Accept-Language": "ja"}
	got, err := c.Fetch(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}

	want := model.FetchResponse{
		Status: http.StatusNotFound, URL: "https://example.test/final", Body: "<p>rendered</p>",
		Headers: map[string]string{"content-type": "text/html; charset=utf-8"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Fetch() = %+v, want %+v", got, want)
	}

	if seen.Method != http.MethodPost || seen.URL.String() != "https://chrome.example/content" ||
		seen.Header.Get("Authorization") != "Bearer secret-token" {
		t.Errorf("browserless request = %s %s auth %q", seen.Method, seen.URL, seen.Header.Get("Authorization"))
	}

	wantPayload := map[string]any{
		"url": "https://203.0.114.1/page", "setExtraHTTPHeaders": map[string]any{"Accept-Language": "ja"},
	}
	if !reflect.DeepEqual(payload, wantPayload) {
		t.Errorf("payload = %v, want %v", payload, wantPayload)
	}
}

func TestFetchBrowserlessFailures(t *testing.T) {
	failing := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return response(http.StatusUnauthorized, nil, "bad token"), nil
	})
	post := model.FetchRequest{URL: "https://example.test/", Method: http.MethodPost, Browser: true}
	cases := []struct {
		name string
		edit func(*settings.Settings)
		req  model.FetchRequest
		want string
	}{
		{"not configured", nil, model.FetchRequest{URL: "https://example.test/", Method: http.MethodGet, Browser: true}, "browserless not configured"},
		{"non-GET", browserlessSettings, post, "browser requests support only GET without a body"},
		{"private target", browserlessSettings, model.FetchRequest{URL: "http://127.0.0.1/", Method: http.MethodGet, Browser: true}, netguard.ErrForbiddenAddress.Error()},
		{"service error", browserlessSettings, model.FetchRequest{URL: "https://203.0.114.1/", Method: http.MethodGet, Browser: true}, "browserless returned HTTP 401"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newClient(t, nil, failing, tc.edit).Fetch(t.Context(), tc.req)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Fetch() error = %v, want %q", err, tc.want)
			}
		})
	}
}
