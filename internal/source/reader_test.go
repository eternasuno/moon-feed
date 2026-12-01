package source_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
	feedpkg "github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/netguard"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
)

func TestReaderRSS(t *testing.T) {
	const feed = `<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/">
<channel><title>News</title><description>Local news</description><link>https://example.org/</link><language>en</language>
<image><url>https://example.org/logo.png</url><title>News</title><link>https://example.org/</link></image>
<item><title>First</title><link>https://example.org/first</link><description>Summary</description>
<content:encoded><![CDATA[<p>Story</p>]]></content:encoded><author>jane@example.org (Jane)</author>
<category>Local</category><category>News</category><guid>first</guid><pubDate>Sun, 29 Nov 2026 08:00:00 -0500</pubDate></item>
<item><title>Second</title><guid>second</guid><pubDate>invalid date</pubDate></item>
</channel></rss>`
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests.Add(1)
		if req.Method != http.MethodGet {
			t.Errorf("method = %q, want GET", req.Method)
		}

		for name, want := range map[string]string{
			"User-Agent": "Moonfeed test",
			"Accept":     "application/rss+xml, application/atom+xml, application/feed+json, application/json, application/xml, text/xml;q=0.9, */*;q=0.8",
		} {
			if got := req.Header.Get(name); got != want {
				t.Errorf("%s = %q, want %q", name, got, want)
			}
		}

		for _, name := range []string{"If-None-Match", "If-Modified-Since"} {
			if values := req.Header.Values(name); len(values) != 0 {
				t.Errorf("unexpected %s header: %q", name, values)
			}
		}

		fmt.Fprint(w, feed)
	}))
	t.Cleanup(server.Close)

	reader := newReader(t, int64(len(feed)))
	got, err := reader.Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: server.URL})
	if err != nil {
		t.Fatal(err)
	}

	if count := requests.Load(); count != 1 {
		t.Errorf("request count = %d, want 1", count)
	}

	want := source.Result{
		Channel: source.Channel{
			Title: "News", Description: "Local news", Link: "https://example.org/",
			Language: "en", Image: "https://example.org/logo.png",
		},
		Entries: []source.Entry{
			{GUID: "first", PublishedRaw: "Sun, 29 Nov 2026 08:00:00 -0500", Item: item.Item{
				Title: "First", Link: "https://example.org/first", Description: "Summary", Content: "<p>Story</p>",
				Author: "Jane", Categories: []string{"Local", "News"}, PubDate: "2026-11-29T13:00:00Z",
			}},
			{GUID: "second", PublishedRaw: "invalid date", Item: item.Item{Title: "Second", Categories: []string{}}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("result = %#v, want %#v", got, want)
	}

	if key := feedpkg.DedupKey(got.Entries[0]); key != "link:https://example.org/first" {
		t.Errorf("key with link and GUID = %q", key)
	}
}

func TestReaderAtom(t *testing.T) {
	const feed = `<feed xmlns="http://www.w3.org/2005/Atom">
<title>Updates</title><subtitle>Site updates</subtitle><link href="https://example.org/"/>
<entry><title>First</title><id>urn:first</id><updated>2026-11-30T10:00:00+02:00</updated>
<author><email>unnamed@example.org</email></author><author><name>Alex</name></author></entry>
<entry><title>Second</title><id>urn:second</id><published>2026-12-04T00:00:00Z</published>
<updated>2026-11-30T00:00:00Z</updated></entry>
</feed>`
	server := newFeedServer(t, http.StatusOK, feed)
	got, err := newReader(t, 4096).Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: server.URL})
	if err != nil {
		t.Fatal(err)
	}

	want := source.Result{
		Channel: source.Channel{Title: "Updates", Description: "Site updates", Link: "https://example.org/"},
		Entries: []source.Entry{
			{GUID: "urn:first", PublishedRaw: "2026-11-30T10:00:00+02:00", Item: item.Item{
				Title: "First", Author: "Alex", Categories: []string{}, PubDate: "2026-11-30T08:00:00Z",
			}},
			{GUID: "urn:second", PublishedRaw: "2026-12-04T00:00:00Z", Item: item.Item{
				Title: "Second", Categories: []string{},
			}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("result = %#v, want %#v", got, want)
	}
}

func TestReaderJSONFeedFallbacks(t *testing.T) {
	const feed = `{"version":"https://jsonfeed.org/version/1.1","title":"News","items":[{
"id":"first","title":"%s","author":{"name":"Jane"},"authors":[],"date_modified":"2026-11-30T00:00:00Z"
}]}`
	wantTitle := strings.Repeat("界", 1000)
	server := newFeedServer(t, http.StatusOK, fmt.Sprintf(feed, wantTitle+"界"))
	got, err := newReader(t, 4096).Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: server.URL})
	if err != nil {
		t.Fatal(err)
	}

	want := []source.Entry{{GUID: "first", PublishedRaw: "2026-11-30T00:00:00Z", Item: item.Item{
		Title: wantTitle, Author: "Jane", Categories: []string{}, PubDate: "2026-11-30T00:00:00Z",
	}}}
	if !reflect.DeepEqual(got.Entries, want) {
		t.Fatalf("entries did not retain the fallback author and date or truncate the title: %#v", got.Entries)
	}

	if key := feedpkg.DedupKey(got.Entries[0]); key != "id:first" {
		t.Errorf("key with GUID and oversized title = %q", key)
	}
}

func TestReaderDedupUsesFullFields(t *testing.T) {
	for _, tc := range []struct {
		name   string
		markup string
		prefix string
	}{
		{"title", "<title>%s</title>", strings.Repeat("界", 1000)},
		{"content", "<title>News</title><content:encoded>%s</content:encoded>", strings.Repeat("a", 2<<20)},
		{"description", "<description>%s</description>", strings.Repeat("a", 64<<10)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const rss = `<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/">
<channel><title>News</title><item>%s</item><item>%s</item></channel></rss>`
			body := fmt.Sprintf(rss, fmt.Sprintf(tc.markup, tc.prefix+"x"), fmt.Sprintf(tc.markup, tc.prefix+"y"))
			server := newFeedServer(t, http.StatusOK, body)
			got, err := newReader(t, int64(len(body))).Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: server.URL})
			if err != nil {
				t.Fatal(err)
			}

			if len(got.Entries) != 2 {
				t.Fatalf("got %d entries, want 2", len(got.Entries))
			}

			if !reflect.DeepEqual(got.Entries[0].Item, got.Entries[1].Item) {
				t.Fatal("payloads differ after truncation")
			}

			if tracked := feedpkg.Track(got.Entries, 2); len(tracked) != 2 {
				t.Errorf("tracked %d entries, want both upstream identities", len(tracked))
			}
		})
	}
}

func TestReaderUpstreamFailures(t *testing.T) {
	const emptyFeed = `<rss version="2.0"><channel><title>Empty</title></channel></rss>`
	tests := []struct {
		name    string
		status  int
		body    string
		message string
	}{
		{"http status", http.StatusNotModified, "", "upstream returned HTTP 304"},
		{"unparsable", http.StatusOK, "this is not a feed", "parse feed: failed to detect feed type"},
		{"empty channel", http.StatusOK, emptyFeed, "feed has no items"},
		{"oversized body", http.StatusOK, strings.Repeat("x", 129), "response exceeds 128 bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newFeedServer(t, tt.status, tt.body)
			_, err := newReader(t, 128).Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: server.URL})
			appErr := requireErrorCode(t, err, apperr.CodeUpstream)
			if appErr.Message != tt.message {
				t.Errorf("message = %q, want %q", appErr.Message, tt.message)
			}
		})
	}
}

func TestReaderNetworkFailure(t *testing.T) {
	server := newFeedServer(t, http.StatusOK, "")
	server.Close()

	_, err := newReader(t, 128).Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: server.URL})
	appErr := requireErrorCode(t, err, apperr.CodeUpstream)
	if !strings.Contains(appErr.Message, server.URL) || !strings.Contains(appErr.Message, "dial tcp") {
		t.Errorf("message = %q, want the underlying dial error for %s", appErr.Message, server.URL)
	}
}

func TestReaderValidatesBeforeFetching(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	tests := []struct {
		src   source.Source
		field string
	}{
		{source.Source{Kind: "unknown", Value: server.URL}, "source.kind"},
		{source.Source{Kind: source.KindRSSURL, Value: strings.TrimPrefix(server.URL, "http:")}, "source.value"},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			reader := newReader(t, 128)
			reader.Settings = func() settings.Fetch {
				t.Fatal("read settings for an invalid source")

				return settings.Fetch{}
			}
			_, err := reader.Read(t.Context(), tt.src)
			appErr := requireErrorCode(t, err, apperr.CodeValidation)
			if appErr.Field != tt.field {
				t.Errorf("field = %q, want %q", appErr.Field, tt.field)
			}
		})
	}

	if count := requests.Load(); count != 0 {
		t.Errorf("request count = %d, want 0", count)
	}
}

func requireErrorCode(t *testing.T, err error, code string) *apperr.Error {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("error = %#v, want *apperr.Error with code %q", err, code)
	}

	return appErr
}

func newFeedServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		if body != "" {
			fmt.Fprint(w, body)
		}
	}))
	t.Cleanup(server.Close)

	return server
}

func newReader(t *testing.T, maxBodyBytes int64) *source.Reader {
	t.Helper()
	client := netguard.NewClient(true)
	t.Cleanup(client.CloseIdleConnections)

	return &source.Reader{
		Client: client,
		Settings: func() settings.Fetch {
			return settings.Fetch{UserAgent: "Moonfeed test", TimeoutSec: 5, MaxBodyBytes: maxBodyBytes}
		},
		Clock: clock.NewFake(time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)),
	}
}
