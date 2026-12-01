package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/config"
	"github.com/eternasuno/moon-feed/internal/httpapi"
	"github.com/eternasuno/moon-feed/internal/source"
)

const (
	authHost          = "moonfeed.example"
	authPassword      = "fixture-password"
	authLoginBody     = `{"password":"` + authPassword + `"}`
	authWrongPassword = `{"password":"wrong-fixture-password"}`
	authJSON          = "application/json"
	authLifetime      = 30 * 24 * time.Hour
)

func newAuthAPI(scheme string) (http.Handler, *clock.Fake) {
	fake := clock.NewFake(time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC))
	api := httpapi.New(httpapi.Deps{
		Clock:  fake,
		Reader: &source.Reader{},
		Config: config.Config{
			AppURL:        &url.URL{Scheme: scheme, Host: authHost},
			Password:      authPassword,
			SessionSecret: []byte("synthetic-session-secret-for-tests"),
		},
	})

	return api, fake
}

func serveAuth(t *testing.T, api http.Handler, req *http.Request, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s returned %d, want %d (body %q)", req.Method, req.URL.Path, rec.Code, wantStatus, rec.Body.String())
	}

	return rec
}

func authRequest(method, path, body, origin, contentType string, cookie *http.Cookie) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if origin != "" {
		req.Header.Set("Origin", origin)
	}

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	if cookie != nil {
		req.AddCookie(cookie)
	}

	return req
}

func authCookie(t *testing.T, rec *httptest.ResponseRecorder, secure bool) *http.Cookie {
	t.Helper()
	res := rec.Result()
	defer res.Body.Close()
	cookies := res.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}

	cookie := cookies[0]
	if cookie.Name != "moonfeed_session" || cookie.Path != "/" || cookie.Domain != "" {
		t.Fatal("session cookie must use the expected name, root path, and host-only scope")
	}

	if !cookie.HttpOnly || cookie.Secure != secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("session cookie flags HttpOnly=%t Secure=%t SameSite=%v, want true/%t/Lax",
			cookie.HttpOnly, cookie.Secure, cookie.SameSite, secure)
	}

	return cookie
}

func TestAuthSessionLifecycle(t *testing.T) {
	for _, scheme := range []string{"https", "http"} {
		t.Run(scheme, func(t *testing.T) {
			api, fake := newAuthAPI(scheme)
			origin := scheme + "://" + authHost
			secure := scheme == "https"
			login := authRequest(http.MethodPost, "/api/login", authLoginBody, origin, authJSON, nil)
			issued := authCookie(t, serveAuth(t, api, login, http.StatusNoContent), secure)
			if issued.Value == "" || issued.MaxAge != int(authLifetime/time.Second) || !issued.Expires.Equal(fake.Now().Add(authLifetime)) {
				t.Fatal("login must issue a nonempty session cookie with a 30-day lifetime")
			}

			session := authRequest(http.MethodGet, "/api/session", "", "", "", issued)
			rec := serveAuth(t, api, session, http.StatusOK)
			var body struct {
				Authenticated bool `json:"authenticated"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || !body.Authenticated {
				t.Fatalf("expected authenticated session JSON, got %q (%v)", rec.Body.String(), err)
			}

			logout := authRequest(http.MethodPost, "/api/logout", "", origin, authJSON, issued)
			cleared := authCookie(t, serveAuth(t, api, logout, http.StatusNoContent), secure)
			if cleared.Value != "" || cleared.MaxAge >= 0 || cleared.Expires.IsZero() || !cleared.Expires.Before(fake.Now()) {
				t.Fatal("logout must clear and expire the session cookie")
			}

			serveAuth(t, api, authRequest(http.MethodGet, "/api/session", "", "", "", nil), http.StatusUnauthorized)
		})
	}
}

func TestAuthRejectsInvalidSessions(t *testing.T) {
	api, fake := newAuthAPI("https")
	login := authRequest(http.MethodPost, "/api/login", authLoginBody, "", authJSON, nil)
	issued := authCookie(t, serveAuth(t, api, login, http.StatusNoContent), true)
	tampered := *issued
	tampered.Value = "1" + issued.Value
	for _, path := range []string{"/api/session", "/api/script-docs"} {
		serveAuth(t, api, authRequest(http.MethodGet, path, "", "", "", nil), http.StatusUnauthorized)
		serveAuth(t, api, authRequest(http.MethodGet, path, "", "", "", &tampered), http.StatusUnauthorized)
	}

	fake.Advance(authLifetime - time.Millisecond)
	serveAuth(t, api, authRequest(http.MethodGet, "/api/script-docs", "", "", "", issued), http.StatusOK)
	fake.Advance(time.Millisecond)
	for _, path := range []string{"/api/session", "/api/script-docs"} {
		serveAuth(t, api, authRequest(http.MethodGet, path, "", "", "", issued), http.StatusUnauthorized)
	}

	serveAuth(t, api, authRequest(http.MethodPost, "/api/logout", "", "", authJSON, issued), http.StatusUnauthorized)
}

func TestAuthChecksOriginAndJSONForMutations(t *testing.T) {
	api, _ := newAuthAPI("https")
	origin := "https://" + authHost
	login := authRequest(http.MethodPost, "/api/login", authLoginBody, origin, authJSON+"; charset=utf-8", nil)
	issued := authCookie(t, serveAuth(t, api, login, http.StatusNoContent), true)
	for _, route := range []struct{ path, body string }{
		{"/api/login", authLoginBody},
		{"/api/logout", ""},
		{"/api/upstream-info", `{}`},
	} {
		t.Run(route.path, func(t *testing.T) {
			for _, tc := range []struct{ name, origin, contentType string }{
				{"foreign origin", "https://other.example", authJSON},
				{"missing content type", origin, ""},
				{"non-JSON content type", origin, "text/plain"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					req := authRequest(http.MethodPost, route.path, route.body, tc.origin, tc.contentType, issued)
					serveAuth(t, api, req, http.StatusForbidden)
				})
			}
		})
	}

	valid := authRequest(http.MethodPost, "/api/upstream-info", `{}`, origin, authJSON, issued)
	serveAuth(t, api, valid, http.StatusUnprocessableEntity)
}

func TestAuthLoginRateLimitSharedAcrossClients(t *testing.T) {
	api, fake := newAuthAPI("https")
	for i := range 10 {
		req := authRequest(http.MethodPost, "/api/login", authWrongPassword, "", authJSON, nil)
		req.RemoteAddr = fmt.Sprintf("192.0.2.%d:1234", i+1)
		rec := serveAuth(t, api, req, http.StatusUnauthorized)
		if rec.Header().Get("Set-Cookie") != "" {
			t.Fatal("a wrong password must not issue a cookie")
		}
	}

	blocked := authRequest(http.MethodPost, "/api/login", authLoginBody, "", authJSON, nil)
	blocked.RemoteAddr = "192.0.2.11:1234"
	serveAuth(t, api, blocked, http.StatusTooManyRequests)

	fake.Advance(6*time.Second - time.Millisecond)
	serveAuth(t, api, authRequest(http.MethodPost, "/api/login", authLoginBody, "", authJSON, nil), http.StatusTooManyRequests)

	fake.Advance(time.Millisecond)
	wrong := authRequest(http.MethodPost, "/api/login", authWrongPassword, "", authJSON, nil)
	serveAuth(t, api, wrong, http.StatusUnauthorized)
	serveAuth(t, api, authRequest(http.MethodPost, "/api/login", authLoginBody, "", authJSON, nil), http.StatusTooManyRequests)

	fake.Advance(6 * time.Second)
	serveAuth(t, api, authRequest(http.MethodPost, "/api/login", authLoginBody, "", authJSON, nil), http.StatusNoContent)
}
