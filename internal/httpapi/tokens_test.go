package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/apidocs"
	"github.com/eternasuno/moon-feed/internal/apitoken"
)

func TestTokenManagement(t *testing.T) {
	f := newRouteFixture(t, nil)
	created := f.request(t, http.MethodPost, "/api/tokens", `{"name":"Example"}`, http.StatusCreated)
	token := jsonBody[apitoken.Created](t, created)
	if !strings.HasPrefix(token.Secret, "mft_") || len(token.Secret) != 47 || token.ID == "" {
		t.Fatal("create did not return a token and ID")
	}

	metadata := fmt.Sprintf(`{"id":%q,"name":"Example","hint":%q,"created_at":123456,"expires_at":null,"last_used_at":null,"expired":false`, token.ID, token.Secret[len(token.Secret)-4:])
	assertJSON(t, created, metadata+fmt.Sprintf(`,"token":%q}`, token.Secret))
	listed := f.request(t, http.MethodGet, "/api/tokens", "", http.StatusOK)
	assertJSON(t, listed, `[`+metadata+`}]`)
	if strings.Contains(listed.Body.String(), token.Secret) {
		t.Fatal("list exposed the token secret")
	}

	path := "/api/tokens/" + token.ID
	if rec := f.request(t, http.MethodDelete, path, "", http.StatusNoContent); rec.Body.Len() != 0 {
		t.Fatal("delete returned a response body")
	}

	f.request(t, http.MethodDelete, path, "", http.StatusNotFound)
	assertJSON(t, f.request(t, http.MethodGet, "/api/tokens", "", http.StatusOK), `[]`)
}

func TestTokenRoutesRequireSession(t *testing.T) {
	f := newRouteFixture(t, nil)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/tokens"},
		{http.MethodPost, "/api/tokens"},
		{http.MethodDelete, "/api/tokens/unknown"},
		{http.MethodGet, "/api/api-docs"},
	} {
		req := authRequest(route.method, route.path, "", testOrigin, authJSON, nil)
		assertErrorCode(t, serveAuth(t, f.api, req, http.StatusUnauthorized), "unauthorized")
	}
}

func TestTokenMutationsRequireCSRF(t *testing.T) {
	f := newRouteFixture(t, nil)
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/tokens"},
		{http.MethodDelete, "/api/tokens/unknown"},
	} {
		for _, tc := range []struct{ origin, contentType string }{
			{"https://other.example", authJSON},
			{testOrigin, ""},
			{testOrigin, "text/plain"},
		} {
			req := authRequest(route.method, route.path, `{"name":"Example"}`, tc.origin, tc.contentType, f.cookie)
			assertErrorCode(t, serveAuth(t, f.api, req, http.StatusForbidden), "forbidden")
		}
	}
}

func TestTokenValidation(t *testing.T) {
	f := newRouteFixture(t, nil)
	rec := f.request(t, http.MethodPost, "/api/tokens", `{"name":"  "}`, http.StatusUnprocessableEntity)
	if detail := jsonBody[errorBody](t, rec).Error; detail.Code != "validation" || detail.Field != "name" {
		t.Fatalf("unexpected validation error: %+v", detail)
	}
}

func TestAPIDocs(t *testing.T) {
	f := newRouteFixture(t, nil)
	rec := f.request(t, http.MethodGet, "/api/api-docs", "", http.StatusOK)
	if rec.Header().Get("Content-Type") != "text/markdown; charset=utf-8" || rec.Body.String() != string(apidocs.Markdown()) {
		t.Fatal("API docs response differs from the embedded Markdown")
	}
}
