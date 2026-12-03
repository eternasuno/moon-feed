// Package model defines feeds, the feed data supplied to scripts, and ctx.fetch and ctx.llm messages.
package model

import "time"

// Feed describes a configured upstream feed and its effective item limit (the global default when unset).
type Feed struct {
	ID, Name, URL string
	MaxItems      int
}

// FeedData contains fetched data. ID and URL come from the feed.
type FeedData struct {
	ID, URL                  string
	Title, Link, Description *string
	Items                    []Item
}

// FetchRequest is a validated ctx.fetch call. A zero Timeout uses the default fetch timeout.
type FetchRequest struct {
	URL, Method string
	Headers     map[string]string
	Body        string
	Timeout     time.Duration
	Browser     bool
}

// FetchResponse is the final response of a ctx.fetch call; textual bodies are UTF-8.
type FetchResponse struct {
	Status  int
	Headers map[string]string
	Body    string
	URL     string
}

// LLMRequest is a validated ctx.llm call. An empty Model uses the configured default model.
type LLMRequest struct {
	Prompt, System, Model string
	JSON                  bool
}

// LLMUsage describes one dispatched LLM request: the effective model and the token counts the API
// reported. Token counts are nil when the API reported no usage.
type LLMUsage struct {
	Model                     string
	InputTokens, OutputTokens *int64
}

// Item has a fingerprint ID and an optional publication time in UTC Unix milliseconds.
type Item struct {
	ID                                string
	Title, Link, Description, Content *string
	PubDate                           *int64
}
