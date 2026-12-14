package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/eternasuno/moon-feed/internal/apitoken"
	"github.com/eternasuno/moon-feed/internal/catalog"
	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/config"
	"github.com/eternasuno/moon-feed/internal/ids"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/store"
)

const (
	testOrigin = "https://" + authHost
	indexHTML  = "<!doctype html><title>Moonfeed test index</title>"
)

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
	api      http.Handler
	cookie   *http.Cookie
	db       *store.DB
	settings *settings.Service
	clock    *clock.Fake
	tokens   *apitoken.Service
}

func newRouteFixture(t *testing.T, trial trialRunner) routeFixture {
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

	if trial == nil {
		trial = &runner.Runner{
			DB: db, Clock: now, Settings: prefs, Gate: runner.NewGate(prefs.Get().Concurrency),
		}
	}

	catalog := &catalog.Service{DB: db, Clock: now, NewID: newID, Settings: prefs, Compiler: compiler{}, Checker: feedChecker{}}
	var entropy [32 * apitoken.MaxTokens]byte
	for i := range apitoken.MaxTokens {
		entropy[i*32] = byte(i)
	}

	tokens := &apitoken.Service{DB: db, Clock: now, NewID: newID, Rand: bytes.NewReader(entropy[:])}
	deps := Deps{
		Tokens: tokens,
		Config: config.Config{
			AppURL:        &url.URL{Scheme: "https", Host: authHost},
			Password:      authPassword,
			SessionSecret: []byte("test-secret"),
		},
		Clock: now, Feeds: catalog, Scripts: catalog, Outputs: db.Read, Settings: prefs, Trial: trial,
		Static: fstest.MapFS{"index.html": {Data: []byte(indexHTML)}},
	}
	api := New(deps)
	login := authRequest(http.MethodPost, "/api/login", authLoginBody, testOrigin, authJSON, nil)

	return routeFixture{
		api: api, db: db, settings: prefs, clock: now, tokens: tokens,
		cookie: authCookie(t, serveAuth(t, api, login, http.StatusNoContent), true),
	}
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
		{"GET", "/api/feeds"}, {"POST", "/api/feeds"},
		{"GET", "/api/feeds/feed"}, {"PATCH", "/api/feeds/feed"}, {"DELETE", "/api/feeds/feed"},
		{"GET", "/api/scripts"}, {"POST", "/api/scripts"},
		{"GET", "/api/scripts/script"}, {"PATCH", "/api/scripts/script"}, {"DELETE", "/api/scripts/script"},
		{"GET", "/api/scripts/script/runs"}, {"GET", "/api/scripts/script/runs/run"},
		{"POST", "/api/trial"}, {"GET", "/api/settings"}, {"PUT", "/api/settings"},
		{"GET", "/api/script-docs"}, {"GET", "/api/unknown"},
		{"GET", "/api/tokens"}, {"POST", "/api/tokens"},
		{"DELETE", "/api/tokens/unknown"}, {"GET", "/api/api-docs"},
	} {
		req := authRequest(endpoint.method, endpoint.path, "", "", authJSON, nil)
		assertJSON(t, serveAuth(t, api, req, http.StatusUnauthorized), `{"error":{"code":"unauthorized","message":"authentication required"}}`)
	}
}

func TestFeedsCRUD(t *testing.T) {
	f := newRouteFixture(t, nil)
	const collection = "/api/feeds"
	assertJSON(t, f.request(t, "GET", collection, "", http.StatusOK), `[]`)
	f.request(t, "GET", "/api/subscriptions", "", http.StatusNotFound)
	bad := f.request(t, "POST", collection, `{"url":"https://example.com/feed","max_items":0}`, http.StatusUnprocessableEntity)
	detail := jsonBody[struct{ Error map[string]string }](t, bad).Error
	if detail["code"] != "validation" || detail["field"] != "max_items" || detail["message"] == "" {
		t.Fatalf("unexpected validation error: %v", detail)
	}

	body := f.request(t, "POST", collection, `{"url":"https://example.com/feed"}`, http.StatusCreated)
	id := jsonBody[catalog.Feed](t, body).ID
	if id == "" {
		t.Fatal("missing feed ID")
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
	feed := f.request(t, "POST", "/api/feeds", `{"url":"https://example.com/feed"}`, http.StatusCreated)
	feedID := jsonBody[catalog.Feed](t, feed).ID
	saved := f.request(t, "POST", "/api/scripts", `{"name":"Example","code":"return {}","feed_ids":["`+feedID+`"],`+
		`"interval_min":30,"timeout_sec":90,"memory_mib":32,"cache_mib":8}`, http.StatusCreated)
	id := jsonBody[catalog.ScriptDetail](t, saved).ID
	if id == "" {
		t.Fatal("missing script ID")
	}

	path := "/rss/" + id + ".xml"
	summary := `{"id":"` + id + `","name":"Example","interval_min":30,"timeout_sec":90,"memory_mib":32,"cache_mib":8,` +
		`"status":"active","state":"idle","started_at":null,"next_run_at":123456,"last_success_at":null,` +
		`"last_run":null,"auth_required":false,"output_url":"` + testOrigin + path + `","feed_ids":["` + feedID + `"]`
	detailPath := "/api/scripts/" + id
	assertJSON(t, saved, summary+`,"code":"return {}","last_logs":[]}`)
	assertJSON(t, f.request(t, "GET", detailPath, "", http.StatusOK), summary+`,"code":"return {}","last_logs":[]}`)
	assertJSON(t, f.request(t, "GET", "/api/scripts", "", http.StatusOK), `[`+summary+`}]`)
	assertJSON(t, f.request(t, "GET", "/api/stats", "", http.StatusOK), `{"scripts":{"total":1,"active":1,"paused":0,"succeeded":0,"failed":0},"feeds":1,"running":0,"llm":{"tokens_today":0,"daily_limit":0}}`)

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

	paused := strings.Replace(summary, `"status":"active"`, `"status":"paused"`, 1)
	paused = strings.Replace(paused, `"next_run_at":123456`, `"next_run_at":null`, 1)
	paused = strings.Replace(paused, `"last_run":null`, `"last_run":`+runJSON+`}`, 1)
	assertJSON(t, f.request(t, "PATCH", detailPath, `{"status":"paused"}`, http.StatusOK), paused+`,"code":"return {}","last_logs":["line"]}`)
	assertJSON(t, f.request(t, "GET", "/api/scripts", "", http.StatusOK), `[`+paused+`}]`)
	assertJSON(t, f.request(t, "GET", "/api/stats", "", http.StatusOK), `{"scripts":{"total":1,"active":0,"paused":1,"succeeded":1,"failed":0},"feeds":1,"running":0,"llm":{"tokens_today":0,"daily_limit":0}}`)
	reset := strings.Replace(paused, `"timeout_sec":90`, `"timeout_sec":null`, 1)
	assertJSON(t, f.request(t, "PATCH", detailPath, `{"timeout_sec":null}`, http.StatusOK), reset+`,"code":"return {}","last_logs":["line"]}`)

	assertRSS(t, f, id, path)
	f.request(t, "DELETE", "/api/scripts/"+id, "", http.StatusNoContent)
	serveAuth(t, f.api, httptest.NewRequest(http.MethodGet, testOrigin+path, nil), http.StatusNotFound)
}

func TestPathSeparation(t *testing.T) {
	f := newRouteFixture(t, nil)

	for _, test := range []struct {
		name, path, body, contentType string
		cookie                        *http.Cookie
		status                        int
	}{
		{name: "health", path: "/healthz", status: http.StatusOK},
		{name: "SPA root", path: "/", status: http.StatusOK, body: indexHTML},
		{name: "RSS without extension", path: "/rss/unknown", status: http.StatusNotFound},
		{name: "RSS root", path: "/rss/", status: http.StatusNotFound},
		{name: "unknown API route", path: "/api/nope", cookie: f.cookie, status: http.StatusNotFound, contentType: "application/json; charset=utf-8"},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := authRequest(http.MethodGet, testOrigin+test.path, "", "", "", test.cookie)
			rec := serveAuth(t, f.api, req, test.status)
			if got := rec.Header().Get("Content-Type"); test.contentType != "" && got != test.contentType {
				t.Fatalf("Content-Type = %q, want %q", got, test.contentType)
			}

			body := rec.Body.String()
			if test.body != "" && body != test.body {
				t.Fatalf("response body = %q, want %q", body, test.body)
			}

			if test.status == http.StatusNotFound && strings.Contains(body, indexHTML) {
				t.Fatalf("404 included the SPA index: %q", body)
			}
		})
	}
}

func assertRSS(t *testing.T, f routeFixture, id, path string) {
	t.Helper()
	serveAuth(t, f.api, httptest.NewRequest(http.MethodGet, testOrigin+path, nil), http.StatusNotFound)
	const xml = `<rss version="2.0"><channel><title>Published</title></channel></rss>`
	etag := publishRSS(t, f, id, xml)

	rec := serveAuth(t, f.api, httptest.NewRequest(http.MethodGet, testOrigin+path, nil), http.StatusOK)
	if rec.Body.String() != xml || rec.Header().Get("Content-Type") != "application/rss+xml; charset=utf-8" ||
		rec.Header().Get("Cache-Control") != "max-age=300" || rec.Header().Get("ETag") != `"`+etag+`"` || rec.Header().Get("Content-Security-Policy") != "" {
		t.Fatalf("unexpected RSS response: %v %s", rec.Header(), rec.Body)
	}

	conditional := httptest.NewRequest(http.MethodGet, testOrigin+path, nil)
	conditional.Header.Set("If-None-Match", `W/"`+etag+`"`)
	cached := serveAuth(t, f.api, conditional, http.StatusNotModified)
	if cached.Body.Len() != 0 || cached.Header().Get("ETag") != `"`+etag+`"` || cached.Header().Get("Cache-Control") != "max-age=300" {
		t.Fatalf("unexpected 304 response: %v %s", cached.Header(), cached.Body)
	}
}

func publishRSS(t *testing.T, f routeFixture, id, xml string) string {
	t.Helper()
	etag := rss.ETag([]byte(xml))
	_, err := f.db.Write.ExecContext(t.Context(), `INSERT INTO outputs (id, script_id, xml, etag, built_at) VALUES (?, ?, ?, ?, ?)`, ids.UUIDv7(), id, xml, etag, 123456)
	if err != nil {
		t.Fatal(err)
	}

	return etag
}

func TestTrialWireContract(t *testing.T) {
	timeout, memory := 90, 64
	want := runner.TrialRequest{ScriptID: "script", Code: "return {}", FeedIDs: []string{"one", "two"}, TimeoutSec: &timeout, MemoryMiB: &memory}
	const channelDescription = `<p onclick="x()">channel description</p>`
	const itemDescription = `<p onclick="x()">item description</p>`
	feed := &rss.Channel{Title: "Channel", Link: "link", Description: channelDescription, Items: []rss.Item{{
		GUID: "guid", Title: "Item", Link: "item link", Description: itemDescription,
	}}}
	f := newRouteFixture(t, trialFunc(func(ctx context.Context, got runner.TrialRequest) (runner.TrialResult, error) {
		if _, ok := ctx.Deadline(); ok || !reflect.DeepEqual(got, want) {
			t.Fatalf("unexpected trial context or request: %#v", got)
		}

		return runner.TrialResult{
			OK: true, Logs: []string{"started"}, XML: "<rss/>", ElapsedMS: 456,
			Feed: feed,
		}, nil
	}))
	rec := f.request(t, "POST", "/api/trial", `{"script_id":"script","code":"return {}","feed_ids":["one","two"],"timeout_sec":90,"memory_mib":64}`, http.StatusOK)
	assertJSON(t, rec, `{"ok":true,"error":"","logs":["started"],"xml":"<rss/>","elapsed_ms":456,"feed":{"title":"Channel","link":"link","description":"<p>channel description</p>","items":[{"guid":"guid","title":"Item","link":"item link","description":"<p>item description</p>","pub_date":0}]}}`)
	if feed.Description != channelDescription || feed.Items[0].Description != itemDescription {
		t.Fatal("trial preview modified the runner's feed")
	}
}

func TestTrialValidation(t *testing.T) {
	f := newRouteFixture(t, nil)
	for _, test := range []struct{ name, body, want string }{
		{"timeout", `{"code":"return {}","feed_ids":[],"timeout_sec":29}`, `{"error":{"code":"validation","field":"timeout_sec","message":"must be at least 30 seconds"}}`},
		{"memory", `{"code":"return {}","feed_ids":[],"memory_mib":1025}`, `{"error":{"code":"validation","field":"memory_mib","message":"must be at most 1024 MiB"}}`},
		{"feed", `{"code":"return {}","feed_ids":["unknown"]}`, `{"error":{"code":"validation","field":"feed_ids","message":"unknown feed \"unknown\""}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertJSON(t, f.request(t, "POST", "/api/trial", test.body, http.StatusBadRequest), test.want)
		})
	}
}

func TestTrialRequiredFields(t *testing.T) {
	calls := 0
	f := newRouteFixture(t, trialFunc(func(_ context.Context, req runner.TrialRequest) (runner.TrialResult, error) {
		calls++
		if !reflect.DeepEqual(req, runner.TrialRequest{FeedIDs: []string{}}) {
			t.Errorf("unexpected trial request: %#v", req)
		}

		return runner.TrialResult{OK: true, Feed: &rss.Channel{}}, nil
	}))
	token, err := f.tokens.Create(t.Context(), apitoken.CreateInput{Name: "Trial test"})
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/api/trial", "/external/api/v1/trial"} {
		for _, test := range []struct{ name, body, field string }{
			{"missing code", `{"feed_ids":[]}`, "code"},
			{"null code", `{"code":null,"feed_ids":[]}`, "code"},
			{"missing feeds", `{"code":""}`, "feed_ids"},
			{"null feeds", `{"code":"","feed_ids":null}`, "feed_ids"},
			{"empty values", `{"code":"","feed_ids":[]}`, ""},
		} {
			t.Run(path+"/"+test.name, func(t *testing.T) {
				req := authRequest(http.MethodPost, path, test.body, testOrigin, authJSON, f.cookie)
				if path == "/external/api/v1/trial" {
					req = authRequest(http.MethodPost, path, test.body, "", authJSON, nil)
					req.Header.Set("Authorization", "Bearer "+token.Secret)
				}

				before := calls
				if test.field != "" {
					rec := serveAuth(t, f.api, req, http.StatusBadRequest)
					assertJSON(t, rec, `{"error":{"code":"validation","field":"`+test.field+`","message":"is required"}}`)
					if calls != before {
						t.Fatal("invalid request reached the trial runner")
					}

					return
				}

				rec := serveAuth(t, f.api, req, http.StatusOK)
				if calls != before+1 || !reflect.DeepEqual(jsonBody[trialResponse](t, rec).Feed, &trialFeed{Items: []trialItem{}}) {
					t.Fatalf("expected one trial with an empty preview, got %s", rec.Body)
				}
			})
		}
	}
}

func TestSettingsAndScriptDocs(t *testing.T) {
	f := newRouteFixture(t, nil)
	prefs := f.request(t, "GET", "/api/settings", "", http.StatusOK)
	assertJSON(t, prefs, defaultSettingsJSON)
	changed := strings.NewReplacer(
		`"concurrency":2`, `"concurrency":3`,
		`"default_timeout_sec":600`, `"default_timeout_sec":90`,
		`"default_memory_mib":128`, `"default_memory_mib":64`,
		`"default_cache_mib":100`, `"default_cache_mib":20`,
		`"decision_url":""`, `"decision_url":"https://api.example/decide"`,
		`"decision_model":""`, `"decision_model":"decision-model"`,
	).Replace(defaultSettingsJSON)
	keyed := strings.Replace(changed, `"decision_api_key":""`, `"decision_api_key":"decision-secret-1234"`, 1)
	changed = strings.Replace(changed, `"decision_api_key":""`, `"decision_api_key":"••••1234"`, 1)
	updated := f.request(t, "PUT", "/api/settings", keyed, http.StatusOK)
	assertJSON(t, updated, changed)
	assertJSON(t, f.request(t, "GET", "/api/settings", "", http.StatusOK), changed)
	invalid := strings.Replace(changed, `"concurrency":3`, `"concurrency":0`, 1)
	assertJSON(t, f.request(t, "PUT", "/api/settings", invalid, http.StatusUnprocessableEntity), `{"error":{"code":"validation","field":"concurrency","message":"must be between 1 and 8"}}`)

	docs := f.request(t, "GET", "/api/script-docs", "", http.StatusOK)
	if docs.Header().Get("Content-Type") != "text/markdown; charset=utf-8" || !strings.Contains(docs.Body.String(), "guid = item.id") {
		t.Fatalf("unexpected script docs response: %v", docs.Header())
	}
}

const defaultSettingsJSON = `{"concurrency":2,"default_interval_min":60,"default_max_items":20,` +
	`"default_timeout_sec":600,"default_memory_mib":128,"default_cache_mib":100,"user_agent":"Moonfeed/test",` +
	`"browserless_endpoint":"","browserless_token":"","llm_base_url":"","llm_api_key":"","llm_model":"",` +
	`"decision_url":"","decision_api_key":"","decision_model":"",` +
	`"llm_timeout_sec":120,"llm_daily_token_limit":0,"rss_auth_username":"","rss_auth_password":""}`

func TestSettingsMaskAndKeepSecrets(t *testing.T) {
	for _, field := range []string{"browserless_token", "llm_api_key", "decision_api_key", "rss_auth_password"} {
		t.Run(field, func(t *testing.T) {
			f := newRouteFixture(t, nil)
			defaults := defaultSettingsJSON
			if field == "rss_auth_password" {
				defaults = strings.Replace(defaults, `"rss_auth_username":""`, `"rss_auth_username":"reader"`, 1)
			}

			empty := `"` + field + `":""`
			withSecret := func(secret string) string {
				return strings.Replace(defaults, empty, `"`+field+`":`+secret, 1)
			}
			masked := withSecret(`"••••abcd"`)
			steps := []struct{ body, want string }{
				{withSecret(`"secret-token-abcd"`), masked},
				{withSecret(`null`), masked},
				{strings.Replace(defaults, ","+empty, "", 1), masked},
				{defaults, defaults},
			}
			for _, step := range steps {
				assertJSON(t, f.request(t, "PUT", "/api/settings", step.body, http.StatusOK), step.want)
				assertJSON(t, f.request(t, "GET", "/api/settings", "", http.StatusOK), step.want)
			}
		})
	}
}
