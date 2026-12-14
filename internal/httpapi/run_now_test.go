package httpapi

import (
	"net/http"
	"testing"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestRunScript(t *testing.T) {
	f := newRouteFixture(t, nil)
	created := f.request(t, http.MethodPost, "/api/scripts", `{"name":"P","code":"return {}"}`, http.StatusCreated)
	path := "/api/scripts/" + jsonBody[catalog.ScriptDetail](t, created).ID
	rec := f.request(t, http.MethodPost, path+"/run", "", http.StatusNoContent)
	if rec.Body.Len() != 0 {
		t.Fatalf("run returned a response body: %q", rec.Body.String())
	}

	f.request(t, http.MethodPatch, path, `{"status":"paused"}`, http.StatusOK)
	assertErrorCode(t, f.request(t, http.MethodPost, path+"/run", "", http.StatusConflict), "conflict")
	assertErrorCode(t, f.request(t, http.MethodPost, "/api/scripts/unknown/run", "", http.StatusNotFound), "not_found")
}

func TestRunScriptSessionAndCSRF(t *testing.T) {
	f := newRouteFixture(t, nil)
	created := f.request(t, http.MethodPost, "/api/scripts", `{"name":"P","code":"return {}"}`, http.StatusCreated)
	path := "/api/scripts/" + jsonBody[catalog.ScriptDetail](t, created).ID + "/run"
	req := authRequest(http.MethodPost, path, "", testOrigin, authJSON, nil)
	assertErrorCode(t, serveAuth(t, f.api, req, http.StatusUnauthorized), "unauthorized")
	for _, tc := range []struct{ origin, contentType string }{
		{"https://other.example", authJSON},
		{testOrigin, ""},
		{testOrigin, "text/plain"},
	} {
		req := authRequest(http.MethodPost, path, "", tc.origin, tc.contentType, f.cookie)
		assertErrorCode(t, serveAuth(t, f.api, req, http.StatusForbidden), "forbidden")
	}

	req = authRequest(http.MethodPost, path, "", "", authJSON, f.cookie)
	serveAuth(t, f.api, req, http.StatusNoContent)
}
