package scenario

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

const (
	rssUsername = "reader"
	rssPassword = "scenario-reader-password"
)

func TestOutputAccess_PublicOutputIsReadableWithoutCredentials(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.runDue(t)
	f.published(t, id, "Empty")
}

func TestOutputAccess_ProtectedOutputChallengesMissingOrWrongCredentials(t *testing.T) {
	f, id := protectedOutput(t)
	f.configureRSSCredentials(t, rssUsername, rssPassword)

	t.Run("without Basic credentials", func(t *testing.T) {
		assertBasicChallenge(t, f.output(t, id, http.StatusUnauthorized))
	})
	t.Run("with wrong Basic credentials", func(t *testing.T) {
		req := outputRequest(t, id)
		req.SetBasicAuth(rssUsername, "incorrect-reader-password")
		assertBasicChallenge(t, serve(t, f.api, req, http.StatusUnauthorized))
	})
}

func TestOutputAccess_ProtectedOutputAcceptsConfiguredBasicCredentials(t *testing.T) {
	f, id := protectedOutput(t)
	f.configureRSSCredentials(t, rssUsername, rssPassword)
	req := outputRequest(t, id)
	req.SetBasicAuth(rssUsername, rssPassword)
	assertPublishedRSS(t, serve(t, f.api, req, http.StatusOK))
}

func TestOutputAccess_AnAdminSessionDoesNotGrantAccessToAProtectedOutput(t *testing.T) {
	f, id := protectedOutput(t)
	f.configureRSSCredentials(t, rssUsername, rssPassword)
	req := outputRequest(t, id)
	req.AddCookie(f.session)
	assertBasicChallenge(t, serve(t, f.api, req, http.StatusUnauthorized))
}

func TestOutputAccess_ProtectedOutputWithUnsetCredentialsDeniesEveryReader(t *testing.T) {
	for _, tc := range []struct {
		name, username, password string
	}{
		{name: "username unset", password: rssPassword},
		{name: "password unset", username: rssUsername},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, id := protectedOutput(t)
			f.configureRSSCredentials(t, tc.username, tc.password)
			req := outputRequest(t, id)
			req.SetBasicAuth(tc.username, tc.password)
			assertBasicChallenge(t, serve(t, f.api, req, http.StatusUnauthorized))
		})
	}
}

func TestOutputAccess_ProtectedOutputBeforeAnySuccess(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.configureRSSCredentials(t, rssUsername, rssPassword)
	f.patchScript(t, id, catalog.ScriptPatch{AuthRequired: new(true)})
	assertBasicChallenge(t, f.output(t, id, http.StatusUnauthorized))

	req := outputRequest(t, id)
	req.SetBasicAuth(rssUsername, rssPassword)
	serve(t, f.api, req, http.StatusNotFound)
}

func TestOutputAccess_OutputProtectionChangesTakeEffectImmediately(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.runDue(t)
	initial := f.output(t, id, http.StatusOK)
	assertPublishedRSS(t, initial)
	published := initial.Body.String()

	f.configureRSSCredentials(t, rssUsername, rssPassword)
	f.patchScript(t, id, catalog.ScriptPatch{AuthRequired: new(true)})
	assertBasicChallenge(t, f.output(t, id, http.StatusUnauthorized))
	req := outputRequest(t, id)
	req.SetBasicAuth(rssUsername, rssPassword)
	if got := serve(t, f.api, req, http.StatusOK).Body.String(); got != published {
		t.Fatal("enabling protection changed the published output")
	}

	f.patchScript(t, id, catalog.ScriptPatch{AuthRequired: new(false)})
	if got := f.output(t, id, http.StatusOK).Body.String(); got != published {
		t.Fatal("disabling protection changed the published output")
	}
}

func TestPathSeparation_OneListenerServesOutputsTheAPIAndTheUI(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.runDue(t)

	detail := decode[struct {
		OutputURL string `json:"output_url"`
	}](t, f.request(t, http.MethodGet, scriptsPath+"/"+id, nil, http.StatusOK))
	if detail.OutputURL != origin+"/rss/"+id+".xml" {
		t.Fatalf("unexpected output URL %q", detail.OutputURL)
	}

	output := httptest.NewRequestWithContext(t.Context(), http.MethodGet, detail.OutputURL, nil)
	assertPublishedRSS(t, serve(t, f.api, output, http.StatusOK))
	health := httptest.NewRequestWithContext(t.Context(), http.MethodGet, origin+"/healthz", nil)
	serve(t, f.api, health, http.StatusOK)
	root := httptest.NewRequestWithContext(t.Context(), http.MethodGet, origin+"/", nil)
	if got := serve(t, f.api, root, http.StatusOK).Body.String(); got != indexHTML {
		t.Fatalf("SPA index = %q, want %q", got, indexHTML)
	}

	session := httptest.NewRequestWithContext(t.Context(), http.MethodGet, origin+"/api/session", nil)
	serve(t, f.api, session, http.StatusUnauthorized)
}

func TestPathSeparation_ReservedPrefixesAreNotServedByTheUI(t *testing.T) {
	f := newFixture(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, origin+"/rss/unknown", nil)
	if got := serve(t, f.api, req, http.StatusNotFound).Body.String(); strings.Contains(got, indexHTML) {
		t.Fatalf("RSS 404 included the SPA index: %q", got)
	}

	f.request(t, http.MethodGet, "/api/nope", nil, http.StatusNotFound)

	token := f.createToken(t, "Reserved paths", nil)
	rec := f.bearerRequest(t, http.MethodGet, "/external/unknown", token.Secret, nil, http.StatusNotFound)
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("external 404 Content-Type = %q, want application/json", got)
	}

	assertContains(t, rec.Body.String(), `"code":"not_found"`)
}

func protectedOutput(t *testing.T) (*fixture, string) {
	t.Helper()
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.patchScript(t, id, catalog.ScriptPatch{AuthRequired: new(true)})
	f.runDue(t)

	return f, id
}

func (f *fixture) configureRSSCredentials(t *testing.T, username, password string) {
	t.Helper()
	prefs := f.prefs.Get()
	prefs.RSSAuthUsername = username
	prefs.RSSAuthPassword = password
	f.request(t, http.MethodPut, "/api/settings", prefs, http.StatusOK)
}

func assertBasicChallenge(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	const want = `Basic realm="Moonfeed", charset="UTF-8"`
	if got := rec.Header().Get("WWW-Authenticate"); got != want {
		t.Fatalf("WWW-Authenticate = %q, want %q", got, want)
	}
}

func assertPublishedRSS(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if feed := parseRSS(t, rec.Body.String()); feed.Title != "Empty" {
		t.Fatalf("published title = %q, want Empty", feed.Title)
	}
}
