package catalog_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestSubscriptionCRUD(t *testing.T) {
	svc, clock := newService(t)
	ctx := t.Context()
	var checked []string
	svc.Checker = checkerFunc(func(_ context.Context, url string) (string, error) {
		checked = append(checked, url)

		return "Upstream title", nil
	})
	get := require[catalog.Subscription](t)
	list := require[[]catalog.Subscription](t)
	sub := get(svc.CreateSubscription(ctx, catalog.SubscriptionInput{URL: feedURL}))
	want := catalog.Subscription{ID: sub.ID, Name: "Upstream title", URL: feedURL,
		MaxItems: svc.Settings.Get().DefaultMaxItems, CreatedAt: clock.Now().UnixMilli(), UsedBy: []catalog.ScriptRef{}}
	if sub.ID == "" || !reflect.DeepEqual(sub, want) {
		t.Fatalf("create = %+v, want %+v with an ID", sub, want)
	}

	if got := list(svc.ListSubscriptions(ctx)); !reflect.DeepEqual(got, []catalog.Subscription{want}) {
		t.Errorf("list = %+v", got)
	}

	updatedURL := "http://example.test/updated"
	patch := catalog.SubscriptionPatch{Name: new("Renamed"), URL: &updatedURL, MaxItems: new(500)}
	want.Name, want.URL, want.MaxItems = *patch.Name, *patch.URL, *patch.MaxItems
	if got := get(svc.UpdateSubscription(ctx, sub.ID, patch)); !reflect.DeepEqual(got, want) {
		t.Errorf("update = %+v, want %+v", got, want)
	}

	get(svc.UpdateSubscription(ctx, sub.ID, catalog.SubscriptionPatch{URL: &updatedURL}))
	get(svc.UpdateSubscription(ctx, sub.ID, catalog.SubscriptionPatch{Name: patch.Name}))
	if !slices.Equal(checked, []string{feedURL, updatedURL}) {
		t.Errorf("checked URLs = %v", checked)
	}

	if got := get(svc.GetSubscription(ctx, sub.ID)); !reflect.DeepEqual(got, want) {
		t.Errorf("get = %+v, want %+v", got, want)
	}

	if err := svc.DeleteSubscription(ctx, sub.ID); err != nil {
		t.Fatal(err)
	}

	_, err := svc.GetSubscription(ctx, sub.ID)
	assertMissing(t, err)
	_, err = svc.UpdateSubscription(ctx, sub.ID, catalog.SubscriptionPatch{URL: &updatedURL})
	assertMissing(t, err)
	assertMissing(t, svc.DeleteSubscription(ctx, sub.ID))
	if got := list(svc.ListSubscriptions(ctx)); got == nil || len(got) != 0 {
		t.Errorf("list after delete = %#v, want empty array", got)
	}
}

func TestSubscriptionValidation(t *testing.T) {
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
		_, err := svc.CreateSubscription(ctx, catalog.SubscriptionInput{URL: url})
		assertValidation(t, err, "url", "")
	}

	for _, limit := range []int{0, 501} {
		_, err := svc.CreateSubscription(ctx, catalog.SubscriptionInput{URL: feedURL, MaxItems: &limit})
		assertValidation(t, err, "max_items", "")
	}

	if calls != 0 {
		t.Fatalf("checker called %d times on malformed input", calls)
	}

	badURL := "https://example.test/missing"
	_, err := svc.CreateSubscription(ctx, catalog.SubscriptionInput{URL: badURL})
	assertValidation(t, err, "url", "upstream returned HTTP 404")
	sub := require[catalog.Subscription](t)(svc.CreateSubscription(ctx, catalog.SubscriptionInput{URL: feedURL, MaxItems: new(1)}))
	_, err = svc.UpdateSubscription(ctx, sub.ID, catalog.SubscriptionPatch{URL: &badURL, Name: new("Invalid update")})
	assertValidation(t, err, "url", "upstream returned HTTP 404")
	_, err = svc.UpdateSubscription(ctx, sub.ID, catalog.SubscriptionPatch{MaxItems: new(501)})
	assertValidation(t, err, "max_items", "")
	got := require[[]catalog.Subscription](t)(svc.ListSubscriptions(ctx))
	if sub.MaxItems != 1 || !reflect.DeepEqual(got, []catalog.Subscription{sub}) || calls != 3 {
		t.Errorf("after invalid updates: created = %+v, list = %+v, checker calls = %d", sub, got, calls)
	}
}

func TestDeleteSubscriptionRemovesSelections(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()
	get := require[catalog.Subscription](t)
	sub := get(svc.CreateSubscription(ctx, catalog.SubscriptionInput{URL: feedURL}))
	other := get(svc.CreateSubscription(ctx, catalog.SubscriptionInput{URL: feedURL}))
	create := require[catalog.ScriptDetail](t)
	z := create(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Z", SubscriptionIDs: []string{sub.ID, other.ID}}))
	a := create(svc.CreateScript(ctx, catalog.ScriptInput{Name: "A", SubscriptionIDs: []string{sub.ID}}))
	exec(t, svc, `INSERT INTO outputs (id, script_id, xml, etag, built_at) VALUES (?, ?, '<rss/>', 'etag', 1)`, svc.NewID(), a.ID)

	want := []catalog.ScriptRef{{ID: a.ID, Name: a.Name}, {ID: z.ID, Name: z.Name}}
	if got := get(svc.GetSubscription(ctx, sub.ID)).UsedBy; !slices.Equal(got, want) {
		t.Errorf("used_by = %+v, want %+v", got, want)
	}

	if err := svc.DeleteSubscription(ctx, sub.ID); err != nil {
		t.Fatal(err)
	}

	if got := create(svc.GetScript(ctx, a.ID)).SubscriptionIDs; got == nil || len(got) != 0 {
		t.Errorf("A selections = %#v, want empty array", got)
	}

	if got := create(svc.GetScript(ctx, z.ID)).SubscriptionIDs; !slices.Equal(got, []string{other.ID}) {
		t.Errorf("Z selections = %v, want remaining subscription %s", got, other.ID)
	}

	var xml string
	if err := svc.DB.Read.QueryRowContext(ctx, `SELECT xml FROM outputs WHERE script_id = ?`, a.ID).Scan(&xml); err != nil || xml != "<rss/>" {
		t.Errorf("published output = %q, err = %v", xml, err)
	}
}
