package httpapi

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/apidocs"
	"github.com/eternasuno/moon-feed/internal/apitoken"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/runner"
	"github.com/eternasuno/moon-feed/internal/scriptdocs"
)

func (f routeFixture) createToken(t *testing.T, expiresAt *int64) apitoken.Created {
	t.Helper()
	created, err := f.tokens.Create(t.Context(), apitoken.CreateInput{Name: "External test", ExpiresAt: expiresAt})
	if err != nil {
		t.Fatal(err)
	}

	return created
}

func bearerRequest(method, path, body, secret string) *http.Request {
	req := authRequest(method, path, body, "", authJSON, nil)
	req.Header.Set("Authorization", "Bearer "+secret)

	return req
}

func assertErrorCode(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if rec.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("expected a JSON error, got %v", rec.Header())
	}

	if got := jsonBody[errorBody](t, rec).Error.Code; got != want {
		t.Fatalf("error code %q, want %q", got, want)
	}
}

func assertBearerDenied(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	assertErrorCode(t, rec, "unauthorized")
	if rec.Header().Get("WWW-Authenticate") != `Bearer realm="Moonfeed"` || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected authentication headers: %v", rec.Header())
	}
}

func TestExternalAuthentication(t *testing.T) {
	f := newRouteFixture(t, nil)
	id := createProtectedRSS(t, f)
	valid := f.createToken(t, nil)
	expiresAt := f.clock.Now().Add(time.Second).UnixMilli()
	expired := f.createToken(t, &expiresAt)
	deleted := f.createToken(t, nil)
	f.request(t, http.MethodDelete, "/api/tokens/"+deleted.ID, "", http.StatusNoContent)
	f.clock.Advance(time.Second)

	for _, route := range externalRoutes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			path := externalAPIPrefix + strings.ReplaceAll(route.path, "{id}", id)
			for _, tc := range []struct {
				name, header string
				cookie       *http.Cookie
			}{
				{name: "no header"},
				{name: "Basic", header: "Basic xyz"},
				{name: "empty bearer", header: "Bearer "},
				{name: "unknown token", header: "Bearer mft_" + strings.Repeat("A", 42) + "E"},
				{name: "expired token", header: "Bearer " + expired.Secret},
				{name: "deleted token", header: "Bearer " + deleted.Secret},
				{name: "session cookie", cookie: f.cookie},
			} {
				t.Run(tc.name, func(t *testing.T) {
					req := authRequest(route.method, path, "", "", authJSON, tc.cookie)
					if tc.header != "" {
						req.Header.Set("Authorization", tc.header)
					}

					assertBearerDenied(t, serveAuth(t, f.api, req, http.StatusUnauthorized))
				})
			}

			req := bearerRequest(route.method, path, "", valid.Secret)
			req.Header.Set("Authorization", "bEaReR "+valid.Secret)
			rec := httptest.NewRecorder()
			f.api.ServeHTTP(rec, req)
			if rec.Code == http.StatusUnauthorized || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("valid token got status %d and headers %v", rec.Code, rec.Header())
			}
		})
	}
}

func TestExternalUnknownRoutes(t *testing.T) {
	f := newRouteFixture(t, nil)
	token := f.createToken(t, nil).Secret
	id := createProtectedRSS(t, f)
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, externalAPIPrefix + "/feeds"},
		{http.MethodDelete, externalAPIPrefix + "/scripts/" + id},
		{http.MethodGet, "/external/mcp"},
		{http.MethodGet, "/external"},
		{http.MethodGet, "/external/"},
		{http.MethodGet, "/external//api/v1/scripts"},
		{http.MethodGet, "/external/api/../api/v1/scripts"},
	} {
		assertBearerDenied(t, serveAuth(t, f.api, authRequest(route.method, route.path, "", "", "", nil), http.StatusUnauthorized))
		rec := serveAuth(t, f.api, bearerRequest(route.method, route.path, "", token), http.StatusNotFound)
		assertErrorCode(t, rec, "not_found")
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("missing no-store on %s %s", route.method, route.path)
		}
	}
}

func TestExternalBearerHeader(t *testing.T) {
	f := newRouteFixture(t, nil)
	secret := f.createToken(t, nil).Secret
	valid := "Bearer " + secret
	invalid := "Basic xyz"
	for _, tc := range []struct {
		name   string
		values []string
		status int
	}{
		{"valid then invalid", []string{valid, invalid}, http.StatusUnauthorized},
		{"invalid then valid", []string{invalid, valid}, http.StatusUnauthorized},
		{"multiple spaces", []string{"Bearer   " + secret}, http.StatusOK},
		{"tab separator", []string{"Bearer\t" + secret}, http.StatusUnauthorized},
		{"trailing space", []string{valid + " "}, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := authRequest(http.MethodGet, externalAPIPrefix+"/scripts", "", "", "", nil)
			for _, value := range tc.values {
				req.Header.Add("Authorization", value)
			}

			rec := serveAuth(t, f.api, req, tc.status)
			if tc.status == http.StatusUnauthorized {
				assertBearerDenied(t, rec)
			}
		})
	}
}

type authenticatingTokens struct {
	tokens
	authenticate func(context.Context, string) (apitoken.Token, error)
}

func (f authenticatingTokens) Authenticate(ctx context.Context, secret string) (apitoken.Token, error) {
	return f.authenticate(ctx, secret)
}

func TestExternalAuthenticationDeadline(t *testing.T) {
	var authContextError func() error
	fake := authenticatingTokens{authenticate: func(ctx context.Context, _ string) (apitoken.Token, error) {
		authContextError = ctx.Err
		if _, ok := ctx.Deadline(); !ok {
			t.Error("Authenticate received a context without a deadline")
		}

		return apitoken.Token{}, nil
	}}
	api := New(Deps{Tokens: fake})
	req := bearerRequest(http.MethodGet, externalAPIPrefix+"/script-docs", "", "test-token")
	serveAuth(t, api, req, http.StatusOK)
	if authContextError == nil || !errors.Is(authContextError(), context.Canceled) {
		t.Fatal("expected the authentication context to be canceled after Authenticate returned")
	}
}

func TestExternalMutationsCheckJSONWithoutOrigin(t *testing.T) {
	f := newRouteFixture(t, trialFunc(successfulTrial))
	token := f.createToken(t, nil).Secret
	id := createProtectedRSS(t, f)
	for _, route := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPost, "/scripts", `{"name":"Created","code":"return {}","feed_ids":[]}`, http.StatusCreated},
		{http.MethodPatch, "/scripts/" + id, `{"status":"paused"}`, http.StatusOK},
		{http.MethodPost, "/trial", `{"code":"return {}","feed_ids":[]}`, http.StatusOK},
	} {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			for _, origin := range []string{"", "https://other.example"} {
				req := bearerRequest(route.method, externalAPIPrefix+route.path, route.body, token)
				if origin != "" {
					req.Header.Set("Origin", origin)
				}

				serveAuth(t, f.api, req, route.status)
			}

			for _, values := range [][]string{{"text/plain"}, {authJSON, authJSON}, nil} {
				req := bearerRequest(route.method, externalAPIPrefix+route.path, route.body, token)
				req.Header["Content-Type"] = values
				assertJSON(t, serveAuth(t, f.api, req, http.StatusForbidden), `{"error":{"code":"forbidden","message":"application/json content type required"}}`)
			}
		})
	}
}

func TestBearerCannotAccessSessionAPIOrProtectedRSS(t *testing.T) {
	f := newRouteFixture(t, nil)
	token := f.createToken(t, nil).Secret
	for _, path := range []string{"/api/session", "/api/scripts"} {
		req := bearerRequest(http.MethodGet, path, "", token)
		assertErrorCode(t, serveAuth(t, f.api, req, http.StatusUnauthorized), "unauthorized")
	}

	id := createProtectedRSS(t, f)
	publishRSS(t, f, id, rssXML)
	setRSSCredentials(t, f, rssUsername, rssPassword)
	req := bearerRequest(http.MethodGet, "/rss/"+id+".xml", "", token)
	assertRSSDenied(t, serveAuth(t, f.api, req, http.StatusUnauthorized))
}

func TestExternalWireContract(t *testing.T) {
	f := newRouteFixture(t, trialFunc(successfulTrial))
	id := createProtectedRSS(t, f)
	f.request(t, http.MethodPost, "/api/feeds", `{"url":"https://example.com/feed"}`, http.StatusCreated)
	token := f.createToken(t, nil).Secret
	get := func(path string) *httptest.ResponseRecorder {
		return serveAuth(t, f.api, bearerRequest(http.MethodGet, externalAPIPrefix+path, "", token), http.StatusOK)
	}
	summary := "auth_required cache_mib feed_ids id interval_min last_run last_success_at memory_mib name next_run_at output_url started_at state status timeout_sec"
	assertObjectKeys(t, singleObject(t, get("/scripts")), summary)
	assertObjectKeys(t, jsonBody[map[string]any](t, get("/scripts/"+id)),
		"auth_required cache_mib code feed_ids id interval_min last_logs last_run last_success_at memory_mib name next_run_at output_url started_at state status timeout_sec")
	assertObjectKeys(t, singleObject(t, get("/feeds")), "created_at id max_items name url used_by")

	req := bearerRequest(http.MethodPost, externalAPIPrefix+"/trial", `{"code":"return {}","feed_ids":[]}`, token)
	trial := jsonBody[map[string]any](t, serveAuth(t, f.api, req, http.StatusOK))
	assertObjectKeys(t, trial, "elapsed_ms error feed logs ok xml")
	feed, _ := trial["feed"].(map[string]any)
	assertObjectKeys(t, feed, "description items link title")
	items, _ := feed["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("got %d trial items, want one", len(items))
	}

	item, _ := items[0].(map[string]any)
	assertObjectKeys(t, item, "description guid link pub_date title")
	docs := get("/script-docs")
	if docs.Header().Get("Content-Type") != "text/markdown; charset=utf-8" || docs.Body.String() != string(scriptdocs.Markdown()) {
		t.Fatal("script docs response differs from the embedded Markdown")
	}
}

func successfulTrial(context.Context, runner.TrialRequest) (runner.TrialResult, error) {
	return runner.TrialResult{
		OK: true, Logs: []string{}, XML: "<rss/>", ElapsedMS: 12,
		Feed: &rss.Channel{Title: "Trial", Items: []rss.Item{{GUID: "trial-item"}}},
	}, nil
}

func singleObject(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	objects := jsonBody[[]map[string]any](t, rec)
	if len(objects) != 1 {
		t.Fatalf("got %d objects, want one", len(objects))
	}

	return objects[0]
}

func assertObjectKeys(t *testing.T, object map[string]any, want string) {
	t.Helper()
	if got := strings.Join(slices.Sorted(maps.Keys(object)), " "); got != want {
		t.Fatalf("object keys = %q, want %q", got, want)
	}
}

func TestExternalRoutesAreDocumented(t *testing.T) {
	for _, route := range externalRoutes {
		entry := "`" + route.method + " " + route.path + "`"
		if !strings.Contains(string(apidocs.Markdown()), "| "+entry+" |") {
			t.Errorf("route %s missing from embedded docs table", entry)
		}
	}
}

func TestExternalTrialCancelsWithRequest(t *testing.T) {
	started := make(chan context.Context, 1)
	observed := make(chan error, 1)
	trial := trialFunc(func(ctx context.Context, _ runner.TrialRequest) (runner.TrialResult, error) {
		started <- ctx
		<-ctx.Done()
		observed <- ctx.Err()

		return runner.TrialResult{}, nil
	})
	f := newRouteFixture(t, trial)
	req := bearerRequest(http.MethodPost, externalAPIPrefix+"/trial", `{"code":"return {}","feed_ids":[]}`, f.createToken(t, nil).Secret)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	rec := httptest.NewRecorder()
	go func() {
		defer close(done)
		f.api.ServeHTTP(rec, req.WithContext(ctx))
	}()

	select {
	case trialCtx := <-started:
		if _, ok := trialCtx.Deadline(); ok {
			t.Error("external trial received a request deadline")
		}
	case <-done:
		t.Fatalf("request ended before trial started: %d %s", rec.Code, rec.Body)
	}

	cancel()
	<-done
	if err := <-observed; !errors.Is(err, context.Canceled) {
		t.Fatalf("trial saw %v, want context cancellation", err)
	}
}
