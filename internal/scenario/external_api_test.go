package scenario

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/catalog"
	"github.com/eternasuno/moon-feed/internal/scriptdocs"
)

const (
	externalAPI     = "/external/api/v1"
	externalScripts = externalAPI + "/scripts"
)

func TestExternalAPIAccess_RequestsWithoutAValidTokenAreRejected(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct {
		name          string
		authorization string
	}{
		{name: "missing"},
		{name: "empty bearer", authorization: "Bearer "},
		{name: "wrong scheme", authorization: "Basic x"},
		{name: "unknown token", authorization: "Bearer mft_" + strings.Repeat("B", 42) + "A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := newRequest(t, http.MethodGet, externalScripts, nil)
			if tc.authorization != "" {
				req.Header.Set("Authorization", tc.authorization)
			}

			assertBearerChallenge(t, serve(t, f.api, req, http.StatusUnauthorized))
		})
	}
}

func TestExternalAPIAccess_SessionsAndTokensDoNotCrossAreas(t *testing.T) {
	f, id := protectedOutput(t)
	f.configureRSSCredentials(t, rssUsername, rssPassword)
	token := f.createToken(t, "External access", nil)

	f.bearerRequest(t, http.MethodGet, externalScripts, token.Secret, nil, http.StatusOK)
	assertBearerChallenge(t, f.request(t, http.MethodGet, externalScripts, nil, http.StatusUnauthorized))
	f.bearerRequest(t, http.MethodGet, scriptsPath, token.Secret, nil, http.StatusUnauthorized)
	outputPath := outputRequest(t, id).URL.Path
	assertBasicChallenge(t, f.bearerRequest(t, http.MethodGet, outputPath, token.Secret, nil, http.StatusUnauthorized))
}

func TestExternalAPIAccess_ATokenManagesScriptsLikeTheUI(t *testing.T) {
	f := newFixture(t)
	token := f.createToken(t, "Script editor", nil)
	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	feed := f.createFeed(t, "Selected source", atomURL, nil)
	input := catalog.ScriptInput{Name: "P", Code: feedTitle, FeedIDs: []string{feed.ID}}
	created := decode[catalog.ScriptDetail](t, f.bearerRequest(t, http.MethodPost, externalScripts, token.Secret, input, http.StatusCreated))
	if created.ID == "" {
		t.Fatal("script creation did not return an ID")
	}

	sessionList := f.request(t, http.MethodGet, scriptsPath, nil, http.StatusOK)
	assertListedScript(t, sessionList, created.ID, input.Name, feed.ID)
	detailPath := externalScripts + "/" + created.ID
	detail := decode[catalog.ScriptDetail](t, f.bearerRequest(t, http.MethodGet, detailPath, token.Secret, nil, http.StatusOK))
	if detail.ID != created.ID || detail.Code != input.Code {
		t.Fatalf("external script detail = %+v, want script %s with code %q", detail, created.ID, input.Code)
	}

	bad := input
	bad.Code = "local valid = 1\nlocal = 2"
	invalidCreate := f.bearerRequest(t, http.MethodPost, externalScripts, token.Secret, bad, http.StatusUnprocessableEntity)
	assertContains(t, invalidCreate.Body.String(), `"code":"validation"`, `"field":"code"`, "script:2:")
	invalidPatch := f.bearerRequest(t, http.MethodPatch, detailPath, token.Secret, catalog.ScriptPatch{Code: &bad.Code}, http.StatusUnprocessableEntity)
	assertContains(t, invalidPatch.Body.String(), `"code":"validation"`, `"field":"code"`, "script:2:")
	if got := f.script(t, created.ID).Code; got != input.Code {
		t.Fatalf("rejected patch left code %q, want %q", got, input.Code)
	}

	f.bearerRequest(t, http.MethodPatch, detailPath, token.Secret, catalog.ScriptPatch{Code: new(emptyChannel)}, http.StatusOK)
	assertListedScript(t, f.request(t, http.MethodGet, scriptsPath, nil, http.StatusOK), created.ID, input.Name, feed.ID)
	updated := decode[catalog.ScriptDetail](t, f.bearerRequest(t, http.MethodGet, detailPath, token.Secret, nil, http.StatusOK))
	if updated.Code != emptyChannel {
		t.Fatalf("external script code = %q, want %q", updated.Code, emptyChannel)
	}

	if got := f.script(t, created.ID).Code; got != emptyChannel {
		t.Fatalf("session script code = %q, want %q", got, emptyChannel)
	}
}

func TestExternalAPIAccess_ATokenTrialRunsADraft(t *testing.T) {
	f := newFixture(t)
	token := f.createToken(t, "Draft preview", nil)
	id := f.createScript(t, "P", `ctx.cache("k", function() return 17 end); `+emptyChannel)
	f.runDue(t)
	output := f.output(t, id, http.StatusOK).Body.String()
	runsPath := scriptsPath + "/" + id + "/runs"
	runs := decode[[]catalog.RunSummary](t, f.request(t, http.MethodGet, runsPath, nil, http.StatusOK))
	if len(runs) != 1 {
		t.Fatalf("run history before trial has %d runs, want 1", len(runs))
	}

	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	feed := f.createFeed(t, "Draft selection", atomURL, nil)
	const code = `
assert(ctx.cache("k", function() error("k must be cached") end) == 17)
assert(ctx.cache("m", function() ctx.log("computed m"); return 23 end) == 23)
` + feedTitle
	input := trialInput{ScriptID: id, Code: code, FeedIDs: []string{feed.ID}}
	external := f.bearerRequest(t, http.MethodPost, externalAPI+"/trial", token.Secret, input, http.StatusOK)
	assertPreview(t, decode[trialResult](t, external), "Atom channel")
	if got := f.output(t, id, http.StatusOK).Body.String(); got != output {
		t.Fatal("external trial changed published output")
	}

	f.assertCache(t, id, "k", "17")
	f.assertCache(t, id, "m", "")
	if got := decode[[]catalog.RunSummary](t, f.request(t, http.MethodGet, runsPath, nil, http.StatusOK)); !reflect.DeepEqual(got, runs) {
		t.Fatalf("external trial changed run history: got %+v, want %+v", got, runs)
	}

	session := f.request(t, http.MethodPost, "/api/trial", input, http.StatusOK)
	got := decode[map[string]any](t, external)
	want := decode[map[string]any](t, session)
	delete(got, "elapsed_ms")
	delete(want, "elapsed_ms")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("external trial = %+v, want session trial %+v", got, want)
	}
}

func TestExternalAPIAccess_ATokenReadsFeedsAndTheScriptDocumentation(t *testing.T) {
	f := newFixture(t)
	token := f.createToken(t, "Read feeds and docs", nil)
	f.transport.set(atomURL, upstreamResponse{body: oneAtom})
	feed := f.createFeed(t, "Source", atomURL, nil)
	feeds := decode[[]catalog.Feed](t, f.bearerRequest(t, http.MethodGet, externalAPI+"/feeds", token.Secret, nil, http.StatusOK))
	if len(feeds) != 1 || feeds[0].ID != feed.ID || feeds[0].Name != feed.Name || feeds[0].URL != feed.URL {
		t.Fatalf("external feeds = %+v, want only %+v", feeds, feed)
	}

	docs := f.bearerRequest(t, http.MethodGet, externalAPI+"/script-docs", token.Secret, nil, http.StatusOK)
	if got := docs.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/markdown") {
		t.Fatalf("script docs Content-Type = %q, want text/markdown", got)
	}

	if !bytes.Equal(docs.Body.Bytes(), scriptdocs.Markdown()) {
		t.Fatal("external script docs differ from the embedded Markdown")
	}
}

func TestExternalAPIAccess_ATokenStopsWorkingAtItsExpiry(t *testing.T) {
	f := newFixture(t)
	expiresAt := f.clock.Now().Add(time.Hour).UnixMilli()
	expiring := f.createToken(t, "One hour", &expiresAt)
	permanent := f.createToken(t, "No expiry", nil)
	f.bearerRequest(t, http.MethodGet, externalScripts, expiring.Secret, nil, http.StatusOK)
	f.bearerRequest(t, http.MethodGet, externalScripts, permanent.Secret, nil, http.StatusOK)

	f.clock.Advance(time.Hour)
	assertBearerChallenge(t, f.bearerRequest(t, http.MethodGet, externalScripts, expiring.Secret, nil, http.StatusUnauthorized))
	f.bearerRequest(t, http.MethodGet, externalScripts, permanent.Secret, nil, http.StatusOK)
}

func TestExternalAPIAccess_DeletingATokenTakesEffectImmediately(t *testing.T) {
	f := newFixture(t)
	token := f.createToken(t, "To be deleted", nil)
	f.bearerRequest(t, http.MethodGet, externalScripts, token.Secret, nil, http.StatusOK)
	f.request(t, http.MethodDelete, tokensPath+"/"+token.ID, nil, http.StatusNoContent)
	assertBearerChallenge(t, f.bearerRequest(t, http.MethodGet, externalScripts, token.Secret, nil, http.StatusUnauthorized))
}

func TestExternalAPIAccess_TheTokenValueIsShownOnlyOnce(t *testing.T) {
	f := newFixture(t)
	token := f.createToken(t, "One-time plaintext", nil)
	rec := f.request(t, http.MethodGet, tokensPath, nil, http.StatusOK)
	tokens := decode[[]map[string]any](t, rec)
	if len(tokens) != 1 || tokens[0]["id"] != token.ID {
		t.Fatal("token list did not contain the created token's metadata")
	}

	if _, exists := tokens[0]["token"]; exists {
		t.Error("token list included the token field")
	}

	if strings.Contains(rec.Body.String(), token.Secret) {
		t.Error("token list contained the plaintext secret")
	}
}

func assertBearerChallenge(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	const want = `Bearer realm="Moonfeed"`
	if got := rec.Header().Get("WWW-Authenticate"); got != want {
		t.Fatalf("WWW-Authenticate = %q, want %q", got, want)
	}
}

func assertListedScript(t *testing.T, rec *httptest.ResponseRecorder, id, name, feedID string) {
	t.Helper()
	scripts := decode[[]catalog.ScriptSummary](t, rec)
	if len(scripts) != 1 || scripts[0].ID != id || scripts[0].Name != name || !slices.Equal(scripts[0].FeedIDs, []string{feedID}) {
		t.Fatalf("script list = %+v, want only %s (%s) with feed %s", scripts, id, name, feedID)
	}
}
