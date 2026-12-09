package scenario

import (
	"net/http"
	"net/http/httptest"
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
		assertBasicChallenge(t, serve(t, f.rss, req, http.StatusUnauthorized))
	})
}

func TestOutputAccess_ProtectedOutputAcceptsConfiguredBasicCredentials(t *testing.T) {
	f, id := protectedOutput(t)
	f.configureRSSCredentials(t, rssUsername, rssPassword)
	req := outputRequest(t, id)
	req.SetBasicAuth(rssUsername, rssPassword)
	assertPublishedRSS(t, serve(t, f.rss, req, http.StatusOK))
}

func TestOutputAccess_AnAdminSessionDoesNotGrantAccessToAProtectedOutput(t *testing.T) {
	f, id := protectedOutput(t)
	f.configureRSSCredentials(t, rssUsername, rssPassword)
	req := outputRequest(t, id)
	req.AddCookie(f.session)
	assertBasicChallenge(t, serve(t, f.rss, req, http.StatusUnauthorized))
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
			assertBasicChallenge(t, serve(t, f.rss, req, http.StatusUnauthorized))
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
	serve(t, f.rss, req, http.StatusNotFound)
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
	if got := serve(t, f.rss, req, http.StatusOK).Body.String(); got != published {
		t.Fatal("enabling protection changed the published output")
	}

	f.patchScript(t, id, catalog.ScriptPatch{AuthRequired: new(false)})
	if got := f.output(t, id, http.StatusOK).Body.String(); got != published {
		t.Fatal("disabling protection changed the published output")
	}
}

func TestListenerSeparation_TheAdminListenerDoesNotServeOutputURLs(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.runDue(t)
	f.published(t, id, "Empty")
	f.request(t, http.MethodGet, "/", nil, http.StatusOK)

	f.request(t, http.MethodGet, outputRequest(t, id).URL.Path, nil, http.StatusNotFound)
}

func TestListenerSeparation_TheRSSListenerServesOnlyOutputFeedsAndHealth(t *testing.T) {
	f := newFixture(t)
	id := f.createScript(t, "P", emptyChannel)
	f.runDue(t)
	f.published(t, id, "Empty")

	health := httptest.NewRequestWithContext(t.Context(), http.MethodGet, rssOrigin+"/healthz", nil)
	serve(t, f.rss, health, http.StatusOK)

	for _, path := range []string{scriptsPath, "/"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, rssOrigin+path, nil)
		serve(t, f.rss, req, http.StatusNotFound)
	}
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
