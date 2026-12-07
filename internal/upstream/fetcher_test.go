package upstream_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/fingerprint"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
	"github.com/eternasuno/moon-feed/internal/upstream"
)

const feedURL = "https://example.test/feed"

const emptyRSS = `<rss version="2.0"><channel><title>News</title></channel></rss>`

func TestFetchMapsRSSAndAtom(t *testing.T) {
	rss := `<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel>
<title>News</title><link>https://example.test/</link><description>About</description>
<item><title>Story</title><link>https://example.test/story</link><description>Summary</description>
<content:encoded><![CDATA[<p>Body</p>]]></content:encoded>
<pubDate>Tue, 02 Jan 2024 06:04:05 +0300</pubDate></item></channel></rss>`
	atom := `<feed xmlns="http://www.w3.org/2005/Atom">
<title>News</title><link href="https://example.test/"/><subtitle>About</subtitle>
<entry><title>Story</title><link href="https://example.test/story"/><summary>Summary</summary>
<content type="html">&lt;p&gt;Body&lt;/p&gt;</content>
<published>2024-01-02T06:04:05+03:00</published><updated>2024-01-03T06:04:05Z</updated></entry></feed>`
	title, summary, content, link := "Story", "Summary", "<p>Body</p>", "https://example.test/story"
	want := model.FeedData{
		ID: "feed-id", Name: "News source", URL: feedURL, Title: new("News"), Link: new("https://example.test/"), Description: new("About"),
		Items: []model.Item{{
			ID: itemID(&title, &summary, &content, &link), Title: &title, Link: &link,
			Description: &summary, Content: &content, PubDate: new(int64(1704164645000)),
		}},
	}
	for _, tc := range []struct{ name, body string }{{"RSS", rss}, {"Atom", atom}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFetcher(t, respond(http.StatusOK, tc.body))
			got, err := f.Fetch(t.Context(), configuredFeed(10))
			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(got, want) {
				t.Fatalf("mapped feed or items differ: got %+v, items %+v", got, got.Items)
			}
		})
	}
}

func TestFetchLimitsBeforeDeduplicating(t *testing.T) {
	body := `<rss version="2.0"><channel><title>News</title>
<item><title>A</title><pubDate>Tue, 02 Jan 2024 03:04:05 GMT</pubDate></item>
<item><title>A</title></item><item><title>B</title></item></channel></rss>`
	f := newFetcher(t, respond(http.StatusOK, body))
	got, err := f.Fetch(t.Context(), configuredFeed(2))
	if err != nil {
		t.Fatal(err)
	}

	want := []model.Item{{ID: itemID(new("A"), nil, nil, nil), Title: new("A"), PubDate: new(int64(1704164645000))}}
	if !reflect.DeepEqual(got.Items, want) {
		t.Fatalf("items = %+v, want only the first A with its publication date", got.Items)
	}
}

func TestFetchEmptyAndMissingFields(t *testing.T) {
	body := `<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel>
<title></title><link></link><description></description>
<item><title></title><description></description><content:encoded></content:encoded><link></link><pubDate>invalid</pubDate></item>
<item/></channel></rss>`
	f := newFetcher(t, respond(http.StatusOK, body))
	got, err := f.Fetch(t.Context(), configuredFeed(10))
	if err != nil {
		t.Fatal(err)
	}

	want := model.FeedData{ID: "feed-id", Name: "News source", URL: feedURL, Items: []model.Item{{ID: itemID(nil, nil, nil, nil)}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, items %+v, want nil text and date fields and a single fingerprint", got, got.Items)
	}
}

func TestFetchIgnoresRSSFieldFallbacks(t *testing.T) {
	body := `<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"
 xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:atom="http://www.w3.org/2005/Atom"><channel>
 <dc:title>Channel title fallback</dc:title><itunes:summary>Channel summary fallback</itunes:summary>
 <atom:link href="https://example.test/alternate" rel="alternate"/>
 <item><itunes:summary>First</itunes:summary><dc:description>DC fallback</dc:description>
 <dc:title>Item title fallback</dc:title><dc:date>2024-01-02T03:04:05Z</dc:date>
 <atom:summary>Atom fallback</atom:summary><atom:content>Body fallback</atom:content></item>
 <item><itunes:summary>Second</itunes:summary></item>
 <item><itunes:summary>Third</itunes:summary></item></channel></rss>`
	f := newFetcher(t, respond(http.StatusOK, body))
	got, err := f.Fetch(t.Context(), configuredFeed(10))
	if err != nil {
		t.Fatal(err)
	}

	want := model.FeedData{ID: "feed-id", Name: "News source", URL: feedURL, Items: []model.Item{{ID: itemID(nil, nil, nil, nil)}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, items %+v, want one item with no mapped fields", got, got.Items)
	}
}

func TestFetchUsesUpdatedAndAllowsMissingDates(t *testing.T) {
	body := `<feed xmlns="http://www.w3.org/2005/Atom"><title>News</title>
<entry><title>Updated</title><updated>2024-01-02T03:04:05.123Z</updated></entry>
<entry><title>Undated</title></entry></feed>`
	f := newFetcher(t, respond(http.StatusOK, body))
	got, err := f.Fetch(t.Context(), configuredFeed(10))
	if err != nil {
		t.Fatal(err)
	}

	updated, undated := "Updated", "Undated"
	want := []model.Item{
		{ID: itemID(&updated, nil, nil, nil), Title: &updated, PubDate: new(int64(1704164645123))},
		{ID: itemID(&undated, nil, nil, nil), Title: &undated},
	}
	if !reflect.DeepEqual(got.Items, want) {
		t.Fatalf("items = %+v, want updated and undated items in order", got.Items)
	}
}

func TestFetchAcceptsEmptyFeedAtSizeLimit(t *testing.T) {
	body := emptyRSS + strings.Repeat(" ", settings.MaxBodyBytes-len(emptyRSS))
	f := newFetcher(t, respond(http.StatusAccepted, body))
	got, err := f.Fetch(t.Context(), configuredFeed(10))
	if err != nil {
		t.Fatal(err)
	}

	if got.Items == nil || len(got.Items) != 0 {
		t.Fatalf("items = %#v, want an empty slice", got.Items)
	}
}

func TestFetchRejectsInvalidResponses(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		reason string
	}{
		{"HTTP error", http.StatusNotFound, emptyRSS, "HTTP 404"},
		{"JSON Feed", http.StatusOK, `{"version":"https://jsonfeed.org/version/1.1","title":"News","items":[]}`, "unsupported feed type"},
		{"HTML", http.StatusOK, `<html><title>News</title></html>`, "parse feed"},
		{"oversized", http.StatusOK, emptyRSS + strings.Repeat(" ", settings.MaxBodyBytes-len(emptyRSS)+1), fmt.Sprintf("exceeds %d bytes", settings.MaxBodyBytes)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFetcher(t, respond(tc.status, tc.body))
			_, err := f.Fetch(t.Context(), configuredFeed(10))
			if err == nil || !strings.HasPrefix(err.Error(), `feed "News source": `) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("error = %v, want feed name and %q", err, tc.reason)
			}
		})
	}
}

func TestCheckUsesSettingsAndReturnsChannelTitle(t *testing.T) {
	calls := 0
	f := newFetcher(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != http.MethodGet || req.URL.String() != feedURL || req.Header.Get("User-Agent") != "Upstream-test/1.0" {
			t.Fatalf("unexpected request: %s %s, User-Agent %q", req.Method, req.URL, req.Header.Get("User-Agent"))
		}

		deadline, ok := req.Context().Deadline()
		if !ok || time.Until(deadline) > settings.FetchTimeout {
			t.Fatalf("request deadline = %v, want within %s", deadline, settings.FetchTimeout)
		}

		return respond(http.StatusOK, emptyRSS)(req)
	})
	title, err := f.Check(t.Context(), feedURL)
	if err != nil || title != "News" || calls != 1 {
		t.Fatalf("Check = %q, %v after %d requests, want News after one successful request", title, err, calls)
	}
}

func TestFetchPreservesEarlierDeadlineAndTransportError(t *testing.T) {
	var wantDeadline time.Time
	transportErr := errors.New("network unavailable")
	f := newFetcher(t, func(req *http.Request) (*http.Response, error) {
		gotDeadline, ok := req.Context().Deadline()
		if !ok || !gotDeadline.Equal(wantDeadline) {
			t.Fatalf("request deadline = %v, want %v", gotDeadline, wantDeadline)
		}

		return nil, transportErr
	})
	feed := configuredFeed(10)
	feed.URL += "?token=private-token"
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	wantDeadline, _ = ctx.Deadline()
	_, err := f.Fetch(ctx, feed)
	if !errors.Is(err, transportErr) || !strings.HasPrefix(err.Error(), `feed "News source": `) {
		t.Fatalf("Fetch error = %v, want wrapped transport error with feed name", err)
	}

	if strings.Contains(err.Error(), "private-token") {
		t.Fatalf("Fetch error includes the URL token: %v", err)
	}
}

func TestFetchScopesItemIDsToFeed(t *testing.T) {
	body := `<rss version="2.0"><channel><title>News</title><item><title>Same</title></item></channel></rss>`
	f := newFetcher(t, respond(http.StatusOK, body))
	first, err := f.Fetch(t.Context(), configuredFeed(10))
	if err != nil {
		t.Fatal(err)
	}

	other := configuredFeed(10)
	other.ID = "other-feed-id"
	second, err := f.Fetch(t.Context(), other)
	if err != nil {
		t.Fatal(err)
	}

	if first.Items[0].ID == second.Items[0].ID || second.Items[0].ID != fingerprint.Hash(&other.ID, new("Same"), nil, nil, nil) {
		t.Fatalf("item IDs = %q and %q, want distinct IDs framed with each feed ID", first.Items[0].ID, second.Items[0].ID)
	}
}

func itemID(fields ...*string) string {
	return fingerprint.Hash(append([]*string{new("feed-id")}, fields...)...)
}

func configuredFeed(maxItems int) model.Feed {
	return model.Feed{ID: "feed-id", Name: "News source", URL: feedURL, MaxItems: maxItems}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func respond(status int, body string) roundTripFunc {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

func newFetcher(t *testing.T, transport roundTripFunc) *upstream.Fetcher {
	t.Helper()
	db, err := store.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})

	svc, err := settings.Load(t.Context(), db, ids.Sequence(), "test")
	if err != nil {
		t.Fatal(err)
	}

	cfg := svc.Get()
	cfg.UserAgent = "Upstream-test/1.0"
	if err := svc.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}

	return &upstream.Fetcher{Client: &http.Client{Transport: transport}, Settings: svc}
}
