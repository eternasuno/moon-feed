// Package model defines subscriptions, the feed data supplied to scripts and ctx.fetch messages.
package model

import "time"

// Subscription describes an upstream feed and its effective item limit (the global default when unset).
type Subscription struct {
	ID, Name, URL string
	MaxItems      int
}

// Feed contains fetched data. ID and URL come from the subscription.
type Feed struct {
	ID, URL                  string
	Title, Link, Description *string
	Items                    []Item
}

// FetchRequest is a validated ctx.fetch call. A zero Timeout uses the fetch timeout setting.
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

// LLMRequest is a validated ctx.llm call. Empty Model and zero MaxTokens use the settings defaults.
type LLMRequest struct {
	Prompt, System, Model string
	MaxTokens             int
	JSON                  bool
}

// Item has a fingerprint ID and an optional publication time in UTC Unix milliseconds.
type Item struct {
	ID                                string
	Title, Link, Description, Content *string
	PubDate                           *int64
}
