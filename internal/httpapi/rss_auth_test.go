package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	rssUsername = "読者"
	rssPassword = "月のフィード:購読用パスワードです"
	rssXML      = `<rss version="2.0"><channel><title>Protected</title></channel></rss>`
)

func TestProtectedRSS(t *testing.T) {
	f := newRouteFixture(t, nil)
	id := createProtectedRSS(t, f)
	path := "/rss/" + id + ".xml"
	etag := `"` + publishRSS(t, f, id, rssXML) + `"`
	setRSSCredentials(t, f, rssUsername, rssPassword)

	for _, test := range []struct {
		name, user, password, header string
		cookie                       *http.Cookie
		status                       int
	}{
		{name: "anonymous", status: http.StatusUnauthorized},
		{name: "malformed", header: "Basic !!!", status: http.StatusUnauthorized},
		{name: "wrong user", user: "other", password: rssPassword, status: http.StatusUnauthorized},
		{name: "wrong password", user: rssUsername, password: "incorrect", status: http.StatusUnauthorized},
		{name: "correct", user: rssUsername, password: rssPassword, status: http.StatusOK},
		{name: "valid admin session", cookie: f.cookie, status: http.StatusUnauthorized},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				t.Run(method, func(t *testing.T) {
					req := authRequest(method, path, "", "", "", test.cookie)
					if test.user != "" {
						req.SetBasicAuth(test.user, test.password)
					}

					if test.header != "" {
						req.Header.Set("Authorization", test.header)
					}

					rec := serveAuth(t, f.rss, req, test.status)
					if test.status == http.StatusUnauthorized {
						assertRSSDenied(t, rec)
					} else {
						assertProtectedRSSOutput(t, rec, etag, method)
					}
				})
			}
		})
	}
}

func TestProtectedRSSWithUnsetCredentials(t *testing.T) {
	f := newRouteFixture(t, nil)
	id := createProtectedRSS(t, f)
	path := "/rss/" + id + ".xml"
	publishRSS(t, f, id, rssXML)

	for _, test := range []struct{ name, user, password string }{
		{"username only", rssUsername, ""},
		{"password only", "", rssPassword},
		{"both empty", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			setRSSCredentials(t, f, test.user, test.password)
			basic := httptest.NewRequest(http.MethodGet, path, nil)
			basic.SetBasicAuth(test.user, test.password)
			assertRSSDenied(t, serveAuth(t, f.rss, basic, http.StatusUnauthorized))

			session := authRequest(http.MethodGet, path, "", "", "", f.cookie)
			assertRSSDenied(t, serveAuth(t, f.rss, session, http.StatusUnauthorized))
		})
	}
}

func TestProtectedRSSConditional(t *testing.T) {
	f := newRouteFixture(t, nil)
	id := createProtectedRSS(t, f)
	path := "/rss/" + id + ".xml"
	etag := `"` + publishRSS(t, f, id, rssXML) + `"`
	setRSSCredentials(t, f, rssUsername, rssPassword)

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			anonymous := httptest.NewRequest(method, path, nil)
			anonymous.Header.Set("If-None-Match", etag)
			assertRSSDenied(t, serveAuth(t, f.rss, anonymous, http.StatusUnauthorized))

			authorized := httptest.NewRequest(method, path, nil)
			authorized.Header.Set("If-None-Match", etag)
			authorized.SetBasicAuth(rssUsername, rssPassword)
			assertPrivateRSS(t, serveAuth(t, f.rss, authorized, http.StatusNotModified), etag, "")
		})
	}
}

func TestProtectedRSSWithoutOutput(t *testing.T) {
	f := newRouteFixture(t, nil)
	path := "/rss/" + createProtectedRSS(t, f) + ".xml"
	assertRSSDenied(t, serveAuth(t, f.rss, httptest.NewRequest(http.MethodGet, path, nil), http.StatusUnauthorized))

	setRSSCredentials(t, f, rssUsername, rssPassword)
	authorized := httptest.NewRequest(http.MethodGet, path, nil)
	authorized.SetBasicAuth(rssUsername, rssPassword)
	notFound := serveAuth(t, f.rss, authorized, http.StatusNotFound)
	if got := notFound.Header().Get("Cache-Control"); got != "private, no-cache" {
		t.Fatalf("authorized 404 Cache-Control = %q, want private, no-cache", got)
	}

	serveAuth(t, f.rss, httptest.NewRequest(http.MethodGet, "/rss/missing.xml", nil), http.StatusNotFound)
}

func TestScriptAuthRequiredJSON(t *testing.T) {
	f := newRouteFixture(t, nil)
	saved := f.request(t, http.MethodPost, "/api/scripts", `{"name":"Protected","code":"return {}","feed_ids":[],"auth_required":true}`, http.StatusCreated)
	id := jsonBody[struct{ ID string }](t, saved).ID
	if id == "" {
		t.Fatal("missing script ID")
	}

	path := "/api/scripts/" + id
	assertScriptAuthRequired(t, jsonBody[map[string]any](t, saved), id, true)
	assertScriptAuthRequired(t, jsonBody[map[string]any](t, f.request(t, http.MethodGet, path, "", http.StatusOK)), id, true)
	assertScriptListAuthRequired(t, f, id, true)

	patched := f.request(t, http.MethodPatch, path, `{"auth_required":false}`, http.StatusOK)
	assertScriptAuthRequired(t, jsonBody[map[string]any](t, patched), id, false)
	assertScriptAuthRequired(t, jsonBody[map[string]any](t, f.request(t, http.MethodGet, path, "", http.StatusOK)), id, false)
	assertScriptListAuthRequired(t, f, id, false)
}

func createProtectedRSS(t *testing.T, f routeFixture) string {
	t.Helper()
	saved := f.request(t, http.MethodPost, "/api/scripts", `{"name":"Protected","code":"return {}","feed_ids":[]}`, http.StatusCreated)
	id := jsonBody[struct{ ID string }](t, saved).ID
	if _, err := f.db.Write.ExecContext(t.Context(), `UPDATE scripts SET auth_required = 1 WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}

	return id
}

func setRSSCredentials(t *testing.T, f routeFixture, username, password string) {
	t.Helper()
	cfg := f.settings.Get()
	cfg.RSSAuthUsername, cfg.RSSAuthPassword = username, password
	if err := f.settings.Save(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
}

func assertProtectedRSSOutput(t *testing.T, rec *httptest.ResponseRecorder, etag, method string) {
	t.Helper()
	wantBody := rssXML
	if method == http.MethodHead {
		wantBody = ""
	}

	assertPrivateRSS(t, rec, etag, wantBody)
	if got := rec.Header().Get("Content-Type"); got != "application/rss+xml; charset=utf-8" {
		t.Fatalf("unexpected content type %q", got)
	}
}

func assertRSSDenied(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	h := rec.Header()
	if h.Get("WWW-Authenticate") != `Basic realm="Moonfeed", charset="UTF-8"` ||
		h.Get("Cache-Control") != "no-store" || h.Get("ETag") != "" || h.Get("Content-Security-Policy") != "" ||
		strings.Contains(h.Get("Content-Type"), "xml") || strings.Contains(rec.Body.String(), "<") {
		t.Fatalf("unexpected RSS denial: %v %q", h, rec.Body)
	}
}

func assertPrivateRSS(t *testing.T, rec *httptest.ResponseRecorder, etag, body string) {
	t.Helper()
	h := rec.Header()
	if h.Get("Cache-Control") != "private, no-cache" || h.Get("ETag") != etag || rec.Body.String() != body {
		t.Fatalf("unexpected private RSS response: %v %q", h, rec.Body)
	}
}

func assertScriptListAuthRequired(t *testing.T, f routeFixture, id string, want bool) {
	t.Helper()
	list := jsonBody[[]map[string]any](t, f.request(t, http.MethodGet, "/api/scripts", "", http.StatusOK))
	if len(list) != 1 {
		t.Fatalf("expected one script, got %v", list)
	}

	assertScriptAuthRequired(t, list[0], id, want)
}

func assertScriptAuthRequired(t *testing.T, script map[string]any, id string, want bool) {
	t.Helper()
	if script["id"] != id || script["auth_required"] != want {
		t.Fatalf("expected script %s with auth_required=%t, got %v", id, want, script)
	}
}
