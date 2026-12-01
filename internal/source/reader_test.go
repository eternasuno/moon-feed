package source_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
)

const feedURL = "https://example.org/feed"

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestReaderRSS(t *testing.T) {
	const feed = `<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/">
<channel><title>News</title><description>Local news</description><link>https://example.org/</link><language>en</language>
<image><url>https://example.org/logo.png</url><title>News</title><link>https://example.org/</link></image>
<item><title>First</title><link>https://example.org/first</link><description>Summary</description>
<content:encoded><![CDATA[<p>Story</p>]]></content:encoded><author>jane@example.org (Jane)</author>
<category>Local</category><category>News</category><guid>first</guid><pubDate>Sun, 29 Nov 2026 08:00:00 -0500</pubDate></item>
<item><title>Second</title><guid>second</guid><pubDate>invalid date</pubDate></item>
</channel></rss>`
	var requests int
	reader := newReader(int64(len(feed)), func(req *http.Request) (*http.Response, error) {
		requests++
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

		return feedResponse(http.StatusOK, feed), nil
	})

	got, err := reader.Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: feedURL})
	if err != nil {
		t.Fatal(err)
	}

	if requests != 1 {
		t.Errorf("request count = %d, want 1", requests)
	}

	want := source.Result{
		Channel: source.Channel{
			Title: "News", Description: "Local news", Link: "https://example.org/",
			Language: "en", Image: "https://example.org/logo.png",
		},
		Entries: []source.Entry{
			source.NewEntry(item.Item{
				Title: "First", Link: "https://example.org/first", Description: "Summary", Content: "<p>Story</p>",
				Author: "Jane", Categories: []string{"Local", "News"}, PubDate: "2026-11-29T13:00:00Z",
			}),
			source.NewEntry(item.Item{Title: "Second", Categories: []string{}}),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("result = %#v, want %#v", got, want)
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
	reader := newReader(4096, feedTransport(http.StatusOK, feed))
	got, err := reader.Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: feedURL})
	if err != nil {
		t.Fatal(err)
	}

	want := source.Result{
		Channel: source.Channel{Title: "Updates", Description: "Site updates", Link: "https://example.org/"},
		Entries: []source.Entry{
			source.NewEntry(item.Item{
				Title: "First", Author: "Alex", Categories: []string{}, PubDate: "2026-11-30T08:00:00Z",
			}),
			source.NewEntry(item.Item{
				Title: "Second", Categories: []string{},
			}),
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
	fullTitle := wantTitle + "界"
	body := fmt.Sprintf(feed, fullTitle)
	reader := newReader(4096, feedTransport(http.StatusOK, body))
	got, err := reader.Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: feedURL})
	if err != nil {
		t.Fatal(err)
	}

	want := []source.Entry{source.NewEntry(item.Item{
		Title: fullTitle, Author: "Jane", Categories: []string{}, PubDate: "2026-11-30T00:00:00Z",
	})}
	if !reflect.DeepEqual(got.Entries, want) || got.Entries[0].Item.Title != wantTitle {
		t.Fatalf("entries did not retain the fallback author and date or truncate the title: %#v", got.Entries)
	}
}

func TestReaderDedupFingerprint(t *testing.T) {
	const rss = `<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/">
<channel><title>News</title>%s</channel></rss>`
	const entry = `<item><link>%s</link><title>%s</title><content:encoded><![CDATA[%s]]></content:encoded>
<description>Summary</description><guid isPermaLink="false">%s</guid><pubDate>%s</pubDate></item>`
	const link, title, content = "https://Example.org/a%2Fb", "Title", "<p>Body</p>"
	const firstDate, secondDate = "Sun, 29 Nov 2026 08:00:00 GMT", "Mon, 30 Nov 2026 08:00:00 GMT"
	const fingerprint = "021690926a893446288168eed31d8adf71df7dda504f30ca871f4ce53d8f332c"
	const descriptionFingerprint = "aedc382874c4b47c69e1f53d89bc3da9c998f7480b70a5547b3cac88964cbd50"
	for _, tc := range []struct {
		name, link, title, content, guid, date, want string
	}{
		{"original", link, title, content, "first", firstDate, fingerprint},
		{"changed GUID and date", link, title, content, "second", secondDate, fingerprint},
		{"changed link", "https://example.org/a%2Fb", title, content, "first", firstDate, "fa253eff60a0a7ddbb7f0af4bd64bd489ee193a7c4440d1d5d918320d1c55705"},
		{"changed title", link, "Other title", content, "first", firstDate, "d83d5e35ca28dbb737842da2a177803282915573065eaad1556a929450c2c6dd"},
		{"changed body", link, title, "<p>Other body</p>", "first", firstDate, "238b2b4db01019e2c88fcd9c815208841dc0f2ffebd256c299084f2152d827d9"},
		{"description body", link, title, "", "first", firstDate, descriptionFingerprint},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(rss, fmt.Sprintf(entry, tc.link, tc.title, tc.content, tc.guid, tc.date))
			reader := newReader(int64(len(body)), feedTransport(http.StatusOK, body))
			got, err := reader.Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: feedURL})
			if err != nil || len(got.Entries) != 1 {
				t.Fatalf("Read() = %+v, %v, want one entry", got, err)
			}

			if key := got.Entries[0].Key; key != tc.want {
				t.Errorf("key = %q, want %q", key, tc.want)
			}
		})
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
<channel><title>News</title><item><link>https://example.org/same</link>%s</item>
<item><link>https://example.org/same</link>%s</item></channel></rss>`
			body := fmt.Sprintf(rss, fmt.Sprintf(tc.markup, tc.prefix+"x"), fmt.Sprintf(tc.markup, tc.prefix+"y"))
			reader := newReader(int64(len(body)), feedTransport(http.StatusOK, body))
			got, err := reader.Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: feedURL})
			if err != nil {
				t.Fatal(err)
			}

			if len(got.Entries) != 2 {
				t.Fatalf("got %d entries, want 2", len(got.Entries))
			}

			if !reflect.DeepEqual(got.Entries[0].Item, got.Entries[1].Item) {
				t.Fatal("payloads differ after truncation")
			}

			if got.Entries[0].Key == got.Entries[1].Key {
				t.Error("distinct upstream items have the same key")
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
			reader := newReader(128, feedTransport(tt.status, tt.body))
			_, err := reader.Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: feedURL})
			appErr := requireErrorCode(t, err, apperr.CodeUpstream)
			if appErr.Message != tt.message {
				t.Errorf("message = %q, want %q", appErr.Message, tt.message)
			}
		})
	}
}

func TestReaderNetworkFailure(t *testing.T) {
	reader := newReader(128, func(*http.Request) (*http.Response, error) {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
	})

	_, err := reader.Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: feedURL})
	appErr := requireErrorCode(t, err, apperr.CodeUpstream)
	if !strings.Contains(appErr.Message, feedURL) || !strings.Contains(appErr.Message, "dial tcp") {
		t.Errorf("message = %q, want the underlying dial error for %s", appErr.Message, feedURL)
	}
}

func TestReaderFetchTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wantDeadline := time.Now().Add(5 * time.Second)
		reader := newReader(128, func(req *http.Request) (*http.Response, error) {
			deadline, ok := req.Context().Deadline()
			if !ok || !deadline.Equal(wantDeadline) {
				t.Fatalf("request deadline = %v (set: %t), want %v", deadline, ok, wantDeadline)
			}

			<-req.Context().Done()

			return nil, req.Context().Err()
		})

		_, err := reader.Read(t.Context(), source.Source{Kind: source.KindRSSURL, Value: feedURL})
		appErr := requireErrorCode(t, err, apperr.CodeUpstream)
		if !strings.Contains(appErr.Message, context.DeadlineExceeded.Error()) {
			t.Errorf("message = %q, want a deadline exceeded error", appErr.Message)
		}
	})
}

func TestReaderValidatesBeforeFetching(t *testing.T) {
	tests := []struct {
		src   source.Source
		field string
	}{
		{source.Source{Kind: "unknown", Value: feedURL}, "source.kind"},
		{source.Source{Kind: source.KindRSSURL, Value: strings.TrimPrefix(feedURL, "https:")}, "source.value"},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			reader := newReader(128, func(*http.Request) (*http.Response, error) {
				t.Fatal("fetched an invalid source")

				return nil, nil
			})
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
}

func requireErrorCode(t *testing.T, err error, code string) *apperr.Error {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("error = %#v, want *apperr.Error with code %q", err, code)
	}

	return appErr
}

func feedTransport(status int, body string) roundTripFunc {
	return func(*http.Request) (*http.Response, error) {
		return feedResponse(status, body), nil
	}
}

func feedResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"text/plain; charset=utf-8"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func newReader(maxBodyBytes int64, transport roundTripFunc) *source.Reader {
	return &source.Reader{
		Client: &http.Client{Transport: transport},
		Settings: func() settings.Fetch {
			return settings.Fetch{UserAgent: "Moonfeed test", TimeoutSec: 5, MaxBodyBytes: maxBodyBytes}
		},
		Clock: clock.NewFake(time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)),
	}
}
