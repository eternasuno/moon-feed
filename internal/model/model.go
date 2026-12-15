// Package model defines feeds, the feed data supplied to scripts, and ctx.http.fetch, ctx.http.unblock and
// ctx.llm.generate messages.
package model

import "time"

// Feed describes a configured upstream feed and its effective item limit (the global default when unset).
type Feed struct {
	ID, Name, URL string
	MaxItems      int
}

// FeedData contains fetched data. ID, Name and URL come from the feed.
type FeedData struct {
	ID, Name, URL            string
	Title, Link, Description *string
	Items                    []Item
}

// FetchRequest is a validated ctx.http.fetch call. A zero Timeout uses the default fetch timeout.
type FetchRequest struct {
	URL, Method string
	Headers     map[string]string
	Body        string
	Timeout     time.Duration
}

// FetchResponse is the final response of a ctx.http.fetch call; textual bodies are UTF-8.
type FetchResponse struct {
	Status  int
	Headers map[string]string
	Body    string
	URL     string
}

// UnblockRequest is a validated ctx.http.unblock call. A zero Timeout uses the default fetch timeout.
// An empty Proxy disables proxying. A nil WaitSelector skips waiting for a CSS selector.
// A nil Goto leaves navigation to Browserless defaults.
// BestAttempt asks Browserless to return the page as-is if the wait fails or times out.
type UnblockRequest struct {
	URL, Proxy   string
	Timeout      time.Duration
	Goto         *GotoOptions
	WaitSelector *WaitSelector
	BestAttempt  bool
}

// GotoOptions tunes Browserless page navigation. An empty WaitUntil or a zero Timeout leaves
// that field to Browserless.
type GotoOptions struct {
	WaitUntil string
	Timeout   time.Duration
}

// WaitSelector asks Browserless to wait for a CSS match, optionally requiring visibility.
// A zero Timeout leaves the wait duration to Browserless.
type WaitSelector struct {
	Selector string
	Visible  bool
	Timeout  time.Duration
}

// LLMRequest is a validated ctx.llm.generate call; it always uses the configured model.
type LLMRequest struct {
	Prompt, System string
	JSON           bool
}

// DecisionRequest is a validated ctx.llm.decide call. State and Questions are encoded JSON values;
// Model overrides the configured decision model when non-empty.
type DecisionRequest struct {
	State, Questions []byte
	Model            string
}

// LLMUsage describes one dispatched LLM request: the effective model and the token counts the API
// reported. Token counts are nil when the API reported no usage.
type LLMUsage struct {
	Model                     string
	InputTokens, OutputTokens *int64
}

// Item has an ID unique across feeds and an optional publication time in UTC Unix milliseconds.
type Item struct {
	ID                                string
	Title, Link, Description, Content *string
	PubDate                           *int64
}
