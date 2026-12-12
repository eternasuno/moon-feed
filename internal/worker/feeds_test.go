package worker

import (
	"context"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/model"
)

type feedBudgetFetcher struct{}

func (feedBudgetFetcher) Fetch(_ context.Context, feed model.Feed) (model.FeedData, error) {
	return model.FeedData{ID: feed.ID, Name: feed.Name, URL: feed.URL}, nil
}

func TestFeedBudgetIncludesNames(t *testing.T) {
	host := childHost{
		feedFetcher: feedBudgetFetcher{},
		feeds:       []model.Feed{{ID: "1", Name: "One", URL: "first"}, {ID: "2", Name: "Two", URL: "second"}},
		memory:      19,
	}
	if feeds, err := host.Feeds(t.Context()); err != nil || len(feeds) != 2 {
		t.Fatalf("Feeds at the byte limit = %v, %v, want two feeds", feeds, err)
	}

	host.feeds[1].Name += "!"
	if _, err := host.Feeds(t.Context()); err == nil || !strings.Contains(err.Error(), "feed data exceeds the memory limit") {
		t.Fatalf("Feeds above the byte limit error = %v, want feed budget error", err)
	}
}
