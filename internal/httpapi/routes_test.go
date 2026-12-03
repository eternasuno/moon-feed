package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/config"
	"github.com/eternasuno/moon-feed/internal/httpapi"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

const testOrigin = "https://" + authHost

type feedChecker struct{}

func (feedChecker) Check(ctx context.Context, _ string) (string, error) {
	if _, ok := ctx.Deadline(); !ok {
		return "", errors.New("missing fetch deadline")
	}

	return "Upstream title", nil
}

type compiler struct{}

func (compiler) Check(code string) error { return sandbox.Check(code) }

type trialFunc func(context.Context, runner.TrialRequest) (runner.TrialResult, error)

func (f trialFunc) Trial(ctx context.Context, input runner.TrialRequest) (runner.TrialResult, error) {
	return f(ctx, input)
}

type routeFixture struct {
	api    http.Handler
	cookie *http.Cookie
	db     *store.DB
}

func newRouteFixture(t *testing.T, trial trialFunc) routeFixture {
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

	now := clock.NewFake(time.UnixMilli(123456))
	newID := ids.Sequence()
	prefs, err := settings.Load(t.Context(), db, newID, "test")
	if err != nil {
		t.Fatal(err)
	}

	catalog := &catalog.Service{DB: db, Clock: now, NewID: newID, Settings: prefs, Compiler: compiler{}, Checker: feedChecker{}}
	api := httpapi.New(httpapi.Deps{
		Config: config.Config{AppURL: &url.URL{Scheme: "https", Host: authHost}, Password: authPassword, SessionSecret: []byte("test-secret")},
		Clock:  now, Subscriptions: catalog, Scripts: catalog, Outputs: db.Read, Settings: prefs, Trial: trial,
	})
	login := authRequest(http.MethodPost, "/api/login", authLoginBody, testOrigin, authJSON, nil)

	return routeFixture{api: api, db: db, cookie: authCookie(t, serveAuth(t, api, login, http.StatusNoContent), true)}
}

func (f routeFixture) request(t *testing.T, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()

	return serveAuth(t, f.api, authRequest(method, path, body, testOrigin, authJSON, f.cookie), status)
}

func jsonBody[T any](t *testing.T, result *httptest.ResponseRecorder) T {
	t.Helper()
	var body T
	if err := json.Unmarshal(result.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", result.Body.String(), err)
	}

	return body
}

func assertJSON(t *testing.T, result *httptest.ResponseRecorder, expected string) {
	t.Helper()
	var want any
	if err := json.Unmarshal([]byte(expected), &want); err != nil {
		t.Fatal(err)
	}

	if got := jsonBody[any](t, result); !reflect.DeepEqual(got, want) {
		t.Fatalf("response %s, want %s", result.Body, expected)
	}
}

func TestAPIRoutesRequireSession(t *testing.T) {
	api, _ := newAuthAPI("https")
	for _, endpoint := range []struct{ method, path string }{
		{"POST", "/api/logout"}, {"GET", "/api/session"}, {"GET", "/api/stats"},
		{"GET", "/api/subscriptions"}, {"POST", "/api/subscriptions"},
		{"GET", "/api/subscriptions/sub"}, {"PATCH", "/api/subscriptions/sub"}, {"DELETE", "/api/subscriptions/sub"},
		{"GET", "/api/scripts"}, {"POST", "/api/scripts"},
		{"GET", "/api/scripts/script"}, {"PATCH", "/api/scripts/script"}, {"DELETE", "/api/scripts/script"},
		{"GET", "/api/scripts/script/runs"}, {"GET", "/api/scripts/script/runs/run"},
		{"POST", "/api/trial"}, {"GET", "/api/settings"}, {"PUT", "/api/settings"},
		{"GET", "/api/script-docs"}, {"GET", "/api/unknown"},
	} {
		req := authRequest(endpoint.method, endpoint.path, "", "", authJSON, nil)
		assertJSON(t, serveAuth(t, api, req, http.StatusUnauthorized), `{"error":{"code":"unauthorized","message":"authentication required"}}`)
	}
}

func TestSubscriptionsCRUD(t *testing.T) {
	f := newRouteFixture(t, nil)
	const collection = "/api/subscriptions"
	assertJSON(t, f.request(t, "GET", collection, "", http.StatusOK), `[]`)
	bad := f.request(t, "POST", collection, `{"url":"https://example.com/feed","max_items":0}`, http.StatusUnprocessableEntity)
	detail := jsonBody[struct{ Error map[string]string }](t, bad).Error
	if detail["code"] != "validation" || detail["field"] != "max_items" || detail["message"] == "" {
		t.Fatalf("unexpected validation error: %v", detail)
	}

	body := f.request(t, "POST", collection, `{"url":"https://example.com/feed"}`, http.StatusCreated)
	id := jsonBody[catalog.Subscription](t, body).ID
	if id == "" {
		t.Fatal("missing subscription ID")
	}

	detailPath := collection + "/" + id
	expected := `{"id":"` + id + `","name":"Upstream title","url":"https://example.com/feed","max_items":null,"created_at":123456,"used_by":[]}`
	assertJSON(t, body, expected)
	assertJSON(t, f.request(t, "GET", detailPath, "", http.StatusOK), expected)
	assertJSON(t, f.request(t, "GET", collection, "", http.StatusOK), `[`+expected+`]`)

	patched := f.request(t, "PATCH", detailPath, `{"name":"Edited","url":"https://example.com/edited","max_items":5}`, http.StatusOK)
	assertJSON(t, patched, `{"id":"`+id+`","name":"Edited","url":"https://example.com/edited","max_items":5,"created_at":123456,"used_by":[]}`)
	f.request(t, "DELETE", detailPath, "", http.StatusNoContent)
	f.request(t, "GET", detailPath, "", http.StatusNotFound)
	assertJSON(t, f.request(t, "GET", collection, "", http.StatusOK), `[]`)
}

func TestScriptsStatsAndPublicOutput(t *testing.T) {
	f := newRouteFixture(t, nil)
	saved := f.request(t, "POST", "/api/scripts", `{"name":"Example","code":"return {}","subscription_ids":[]}`, http.StatusCreated)
	id := jsonBody[catalog.ScriptDetail](t, saved).ID
	if id == "" {
		t.Fatal("missing script ID")
	}

	path := "/rss/" + id + ".xml"
	summary := `{"id":"` + id + `","name":"Example","interval_min":null,"status":"never","last_started_at":null,"last_finished_at":null,"last_success_at":null,"last_error":"","output_url":"` + testOrigin + path + `","subscription_ids":[]`
	assertJSON(t, saved, summary+`,"code":"return {}","last_logs":[]}`)
	assertJSON(t, f.request(t, "GET", "/api/scripts/"+id, "", http.StatusOK), summary+`,"code":"return {}","last_logs":[]}`)
	assertJSON(t, f.request(t, "GET", "/api/scripts", "", http.StatusOK), `[`+summary+`}]`)
	assertJSON(t, f.request(t, "GET", "/api/stats", "", http.StatusOK), `{"scripts":{"total":1,"succeeded":0,"failed":0},"subscriptions":0,"running":0,"llm":{"tokens_today":0,"daily_limit":0}}`)

	assertJSON(t, f.request(t, "GET", "/api/scripts/"+id+"/runs", "", http.StatusOK), `[]`)
	_, err := f.db.Write.ExecContext(t.Context(), `INSERT INTO runs (id, script_id, started_at, finished_at, status, error, logs, item_count)
		VALUES ('run-1', ?, 1, 2, 'succeeded', '', '["line"]', 4)`, id)
	if err != nil {
		t.Fatal(err)
	}

	runJSON := `{"id":"run-1","started_at":1,"finished_at":2,"status":"succeeded","error":"","item_count":4`
	assertJSON(t, f.request(t, "GET", "/api/scripts/"+id+"/runs", "", http.StatusOK), `[`+runJSON+`}]`)
	assertJSON(t, f.request(t, "GET", "/api/scripts/"+id+"/runs/run-1", "", http.StatusOK), runJSON+`,"logs":["line"]}`)
	f.request(t, "GET", "/api/scripts/"+id+"/runs/missing", "", http.StatusNotFound)
	f.request(t, "GET", "/api/scripts/missing/runs", "", http.StatusNotFound)

	assertRSS(t, f, id, path)
	f.request(t, "DELETE", "/api/scripts/"+id, "", http.StatusNoContent)
	serveAuth(t, f.api, httptest.NewRequest(http.MethodGet, path, nil), http.StatusNotFound)
}

func assertRSS(t *testing.T, f routeFixture, id, path string) {
	t.Helper()
	serveAuth(t, f.api, httptest.NewRequest(http.MethodGet, path, nil), http.StatusNotFound)
	const xml = `<rss version="2.0"><channel><title>Published</title></channel></rss>`
	etag := rss.ETag([]byte(xml))
	_, err := f.db.Write.ExecContext(t.Context(), `INSERT INTO outputs (id, script_id, xml, etag, built_at) VALUES (?, ?, ?, ?, ?)`, ids.UUIDv7(), id, xml, etag, 123456)
	if err != nil {
		t.Fatal(err)
	}

	rec := serveAuth(t, f.api, httptest.NewRequest(http.MethodGet, path, nil), http.StatusOK)
	if rec.Body.String() != xml || rec.Header().Get("Content-Type") != "application/rss+xml; charset=utf-8" ||
		rec.Header().Get("Cache-Control") != "max-age=300" || rec.Header().Get("ETag") != `"`+etag+`"` || rec.Header().Get("Content-Security-Policy") != "" {
		t.Fatalf("unexpected RSS response: %v %s", rec.Header(), rec.Body)
	}

	conditional := httptest.NewRequest(http.MethodGet, path, nil)
	conditional.Header.Set("If-None-Match", `W/"`+etag+`"`)
	cached := serveAuth(t, f.api, conditional, http.StatusNotModified)
	if cached.Body.Len() != 0 || cached.Header().Get("ETag") != `"`+etag+`"` || cached.Header().Get("Cache-Control") != "max-age=300" {
		t.Fatalf("unexpected 304 response: %v %s", cached.Header(), cached.Body)
	}
}

func TestTrialWireContract(t *testing.T) {
	want := runner.TrialRequest{ScriptID: "script", Code: "return {}", SubscriptionIDs: []string{"one", "two"}}
	called := false
	f := newRouteFixture(t, func(ctx context.Context, got runner.TrialRequest) (runner.TrialResult, error) {
		called = true
		if _, ok := ctx.Deadline(); ok || !reflect.DeepEqual(got, want) {
			t.Fatalf("unexpected trial context or request: %#v", got)
		}

		return runner.TrialResult{
			OK: true, Logs: []string{"started"}, XML: "<rss/>", ElapsedMS: 456,
			Feed: &rss.Channel{Title: "Channel", Link: "link", Description: "channel description", Items: []rss.Item{{GUID: "guid", Title: "Item", Link: "item link", Description: "item description", PubDate: 0}}},
		}, nil
	})
	rec := f.request(t, "POST", "/api/trial", `{"script_id":"script","code":"return {}","subscription_ids":["one","two"]}`, http.StatusOK)
	assertJSON(t, rec, `{"ok":true,"error":"","logs":["started"],"xml":"<rss/>","elapsed_ms":456,"feed":{"title":"Channel","link":"link","description":"channel description","items":[{"guid":"guid","title":"Item","link":"item link","description":"item description","pub_date":0}]}}`)
	if !called {
		t.Fatal("trial runner was never called")
	}
}

func TestSettingsAndScriptDocs(t *testing.T) {
	f := newRouteFixture(t, nil)
	prefs := f.request(t, "GET", "/api/settings", "", http.StatusOK)
	assertJSON(t, prefs, defaultSettingsJSON)
	changed := strings.Replace(prefs.Body.String(), `"concurrency":2`, `"concurrency":3`, 1)
	updated := f.request(t, "PUT", "/api/settings", changed, http.StatusOK)
	assertJSON(t, updated, changed)
	assertJSON(t, f.request(t, "GET", "/api/settings", "", http.StatusOK), changed)
	invalid := strings.Replace(changed, `"concurrency":3`, `"concurrency":0`, 1)
	assertJSON(t, f.request(t, "PUT", "/api/settings", invalid, http.StatusUnprocessableEntity), `{"error":{"code":"validation","field":"concurrency","message":"must be between 1 and 8"}}`)

	docs := f.request(t, "GET", "/api/script-docs", "", http.StatusOK)
	if docs.Header().Get("Content-Type") != "text/markdown; charset=utf-8" || !strings.Contains(docs.Body.String(), "ctx.hash(feed.id, item.id)") {
		t.Fatalf("unexpected script docs response: %v", docs.Header())
	}
}

const defaultSettingsJSON = `{"concurrency":2,"min_interval_min":15,"default_interval_min":60,"default_max_items":20,"run_deadline_sec":600,"max_input_bytes":33554432,"max_output_bytes":8388608,"user_agent":"Moonfeed/test","fetch_timeout_sec":30,"max_body_bytes":5242880,"cache_max_entry_bytes":1048576,"cache_max_entries":10000,"cache_max_total_bytes":104857600,"browserless_endpoint":"","browserless_token":"","llm_base_url":"","llm_api_key":"","llm_model":"","llm_timeout_sec":120,"llm_default_max_tokens":1024,"llm_max_tokens_cap":8192,"llm_daily_token_limit":0}`

func TestSettingsMaskAndKeepSecrets(t *testing.T) {
	for _, field := range []string{"browserless_token", "llm_api_key"} {
		t.Run(field, func(t *testing.T) {
			f := newRouteFixture(t, nil)
			empty := `"` + field + `":""`
			withSecret := func(secret string) string {
				return strings.Replace(defaultSettingsJSON, empty, `"`+field+`":`+secret, 1)
			}
			masked := withSecret(`"••••abcd"`)
			steps := []struct{ body, want string }{
				{withSecret(`"secret-token-abcd"`), masked},
				{withSecret(`null`), masked},
				{strings.Replace(defaultSettingsJSON, ","+empty, "", 1), masked},
				{defaultSettingsJSON, defaultSettingsJSON},
			}
			for _, step := range steps {
				assertJSON(t, f.request(t, "PUT", "/api/settings", step.body, http.StatusOK), step.want)
				assertJSON(t, f.request(t, "GET", "/api/settings", "", http.StatusOK), step.want)
			}
		})
	}
}
