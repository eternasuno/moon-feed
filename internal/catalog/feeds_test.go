package catalog_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestFeedCRUD(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	var checked []string
	svc.Checker = checkerFunc(func(_ context.Context, url string) (string, error) {
		checked = append(checked, url)

		return "Upstream title", nil
	})
	get := require[catalog.Feed](t)
	list := require[[]catalog.Feed](t)
	feed := get(svc.CreateFeed(ctx, catalog.FeedInput{URL: feedURL}))
	want := catalog.Feed{ID: feed.ID, Name: "Upstream title", URL: feedURL,
		MaxItems: nil, CreatedAt: clock.Now().UnixMilli(), UsedBy: []catalog.ScriptRef{}}
	if feed.ID == "" || !reflect.DeepEqual(feed, want) {
		t.Fatalf("create = %+v, want %+v with an ID", feed, want)
	}

	if got := list(svc.ListFeeds(ctx)); !reflect.DeepEqual(got, []catalog.Feed{want}) {
		t.Errorf("list = %+v", got)
	}

	updatedURL := "http://example.test/updated"
	patch := catalog.FeedPatch{Name: new("Renamed"), URL: &updatedURL, MaxItems: catalog.Some(500)}
	want.Name, want.URL, want.MaxItems = *patch.Name, *patch.URL, patch.MaxItems.Value
	if got := get(svc.UpdateFeed(ctx, feed.ID, patch)); !reflect.DeepEqual(got, want) {
		t.Errorf("update = %+v, want %+v", got, want)
	}

	get(svc.UpdateFeed(ctx, feed.ID, catalog.FeedPatch{URL: &updatedURL}))
	get(svc.UpdateFeed(ctx, feed.ID, catalog.FeedPatch{Name: patch.Name}))
	if !slices.Equal(checked, []string{feedURL, updatedURL}) {
		t.Errorf("checked URLs = %v", checked)
	}

	if got := get(svc.GetFeed(ctx, feed.ID)); !reflect.DeepEqual(got, want) {
		t.Errorf("get = %+v, want %+v", got, want)
	}

	assertFeedDeleted(t, svc, feed.ID, updatedURL)
}

func assertFeedDeleted(t *testing.T, svc *catalog.Service, id, url string) {
	t.Helper()
	ctx := t.Context()
	if err := svc.DeleteFeed(ctx, id); err != nil {
		t.Fatal(err)
	}

	_, err := svc.GetFeed(ctx, id)
	assertMissing(t, err)
	_, err = svc.UpdateFeed(ctx, id, catalog.FeedPatch{URL: &url})
	assertMissing(t, err)
	_, err = svc.UpdateFeed(ctx, id, catalog.FeedPatch{})
	assertMissing(t, err)
	assertMissing(t, svc.DeleteFeed(ctx, id))
	if got := require[[]catalog.Feed](t)(svc.ListFeeds(ctx)); got == nil || len(got) != 0 {
		t.Errorf("list after delete = %#v, want empty array", got)
	}
}

func TestFeedValidation(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()
	calls := 0
	svc.Checker = checkerFunc(func(_ context.Context, url string) (string, error) {
		calls++
		if url != feedURL {
			return "", errors.New("upstream returned HTTP 404")
		}

		return "Feed", nil
	})

	for _, url := range []string{"", "example.test/feed", "ftp://example.test", "https://:80/feed"} {
		_, err := svc.CreateFeed(ctx, catalog.FeedInput{URL: url})
		assertValidation(t, err, "url", "")
	}

	for _, limit := range []int{0, 501} {
		_, err := svc.CreateFeed(ctx, catalog.FeedInput{URL: feedURL, MaxItems: &limit})
		assertValidation(t, err, "max_items", "")
	}

	if calls != 0 {
		t.Fatalf("checker called %d times on malformed input", calls)
	}

	badURL := "https://example.test/missing"
	_, err := svc.CreateFeed(ctx, catalog.FeedInput{URL: badURL})
	assertValidation(t, err, "url", "upstream returned HTTP 404")
	feed := require[catalog.Feed](t)(svc.CreateFeed(ctx, catalog.FeedInput{URL: feedURL, MaxItems: new(1)}))
	_, err = svc.UpdateFeed(ctx, feed.ID, catalog.FeedPatch{URL: &badURL, Name: new("Invalid update")})
	assertValidation(t, err, "url", "upstream returned HTTP 404")
	_, err = svc.UpdateFeed(ctx, feed.ID, catalog.FeedPatch{MaxItems: catalog.Some(501)})
	assertValidation(t, err, "max_items", "")
	got := require[[]catalog.Feed](t)(svc.ListFeeds(ctx))
	if *feed.MaxItems != 1 || !reflect.DeepEqual(got, []catalog.Feed{feed}) || calls != 3 {
		t.Errorf("after invalid updates: created = %+v, list = %+v, checker calls = %d", feed, got, calls)
	}
}

func TestDeleteFeedRemovesSelections(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()
	get := require[catalog.Feed](t)
	feed := get(svc.CreateFeed(ctx, catalog.FeedInput{URL: feedURL}))
	other := get(svc.CreateFeed(ctx, catalog.FeedInput{URL: feedURL}))
	create := require[catalog.ScriptDetail](t)
	z := create(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Z", FeedIDs: []string{feed.ID, other.ID}}))
	a := create(svc.CreateScript(ctx, catalog.ScriptInput{Name: "A", FeedIDs: []string{feed.ID}}))
	exec(t, svc, `INSERT INTO outputs (id, script_id, xml, etag, built_at) VALUES (?, ?, '<rss/>', 'etag', 1)`, svc.NewID(), a.ID)

	want := []catalog.ScriptRef{{ID: a.ID, Name: a.Name}, {ID: z.ID, Name: z.Name}}
	if got := get(svc.GetFeed(ctx, feed.ID)).UsedBy; !slices.Equal(got, want) {
		t.Errorf("used_by = %+v, want %+v", got, want)
	}

	if err := svc.DeleteFeed(ctx, feed.ID); err != nil {
		t.Fatal(err)
	}

	if got := create(svc.GetScript(ctx, a.ID)).FeedIDs; got == nil || len(got) != 0 {
		t.Errorf("A selections = %#v, want empty array", got)
	}

	if got := create(svc.GetScript(ctx, z.ID)).FeedIDs; !slices.Equal(got, []string{other.ID}) {
		t.Errorf("Z selections = %v, want remaining feed %s", got, other.ID)
	}

	var xml string
	if err := svc.DB.Read.QueryRowContext(ctx, `SELECT xml FROM outputs WHERE script_id = ?`, a.ID).Scan(&xml); err != nil || xml != "<rss/>" {
		t.Errorf("published output = %q, err = %v", xml, err)
	}
}
