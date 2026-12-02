// Package model defines subscriptions and the feed data supplied to scripts.
package model

// Subscription describes an upstream feed and its item limit.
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

// Item has a fingerprint ID and an optional publication time in UTC Unix milliseconds.
type Item struct {
	ID                                string
	Title, Link, Description, Content *string
	PubDate                           *int64
}
