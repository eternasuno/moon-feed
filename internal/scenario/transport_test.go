package scenario

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

const (
	rssURL       = "https://upstream.test/rss"
	atomURL      = "https://upstream.test/atom"
	rssHeader    = `<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/"><channel><title>RSS channel</title><link>https://upstream.test/</link><description>RSS description</description>`
	rssFooter    = `</channel></rss>`
	rssItem      = `<item><title>RSS item</title><link>https://upstream.test/article</link><description>RSS summary</description><content:encoded>RSS body</content:encoded><pubDate>Thu, 01 Jan 2026 08:00:00 +0000</pubDate></item>`
	emptyRSS     = rssHeader + rssFooter
	oneRSS       = rssHeader + rssItem + rssFooter
	oneAtom      = `<feed xmlns="http://www.w3.org/2005/Atom"><id>urn:feed:atom</id><title>Atom channel</title><link href="https://upstream.test/atom-home"/><subtitle>Atom description</subtitle><entry><id>urn:item:atom</id><title>Atom item</title><link href="https://upstream.test/atom-article"/><summary>Atom summary</summary><content type="text">Atom body</content><published>2026-01-01T09:00:00Z</published></entry></feed>`
	emptyChannel = `return {title="Empty", link="https://publication.test/", description="Empty channel", items={}}`
	feedTitle    = `local f = ctx.feeds()[1]; return {title=f.title, link=f.link, description=f.description, items={}}`
)

type upstreamResponse struct {
	body    string
	status  int
	err     error
	header  http.Header
	barrier *fetchBarrier
}

type fixtureTransport struct {
	mu        sync.Mutex
	responses map[string]upstreamResponse
	requests  []string
}

func (f *fixtureTransport) set(address string, response upstreamResponse) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.responses[address] = response
}

func (f *fixtureTransport) count(address string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, request := range f.requests {
		if request == address {
			count++
		}
	}

	return count
}

func (f *fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	address := req.URL.String()
	f.mu.Lock()
	response, found := f.responses[address]
	f.requests = append(f.requests, address)
	f.mu.Unlock()
	if !found || req.Method != http.MethodGet {
		return nil, fmt.Errorf("unexpected upstream request %s %s", req.Method, address)
	}

	if b := response.barrier; b != nil {
		select {
		case b.entered <- struct{}{}:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}

		select {
		case <-b.release:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}

	if response.err != nil {
		return nil, response.err
	}

	status := response.status
	if status == 0 {
		status = http.StatusOK
	}

	return &http.Response{StatusCode: status, Header: response.header, Body: io.NopCloser(strings.NewReader(response.body))}, nil
}

type fetchBarrier struct {
	entered chan struct{}
	release chan struct{}
}

func (f *fixtureTransport) block(address, body string) *fetchBarrier {
	b := &fetchBarrier{entered: make(chan struct{}, 1), release: make(chan struct{})}
	f.set(address, upstreamResponse{body: body, barrier: b})

	return b
}

func assertContains(t *testing.T, text string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(text, fragment) {
			t.Fatalf("%q does not contain %q", text, fragment)
		}
	}
}
