package httpapi

import (
	"context"
	"errors"
	"net/http"
	"path"
	"strings"
	"unicode"

	"github.com/eternasuno/moon-feed/internal/apitoken"
	"github.com/eternasuno/moon-feed/internal/apperr"
)

const externalAPIPrefix = "/external/api/v1"

type externalRoute struct {
	method  string
	path    string
	handler func(*server, http.ResponseWriter, *http.Request)
}

var externalRoutes = []externalRoute{
	{http.MethodGet, "/scripts", (*server).handleListScripts},
	{http.MethodGet, "/scripts/{id}", (*server).handleGetScript},
	{http.MethodPost, "/scripts", (*server).handleCreateScript},
	{http.MethodPatch, "/scripts/{id}", (*server).handleUpdateScript},
	{http.MethodPost, "/trial", (*server).handleTrial},
	{http.MethodGet, "/feeds", (*server).handleListFeeds},
	{http.MethodGet, "/script-docs", (*server).handleExternalScriptDocs},
}

func isExternalPath(p string) bool {
	return p == "/external" || strings.HasPrefix(p, "/external/")
}

func (s *server) externalHandler() http.Handler {
	external := http.NewServeMux()
	for _, route := range externalRoutes {
		var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route.handler(s, w, r)
		})
		if route.method == http.MethodPost || route.method == http.MethodPatch {
			handler = s.requireJSONContentType(handler)
		}

		if route.path != "/trial" {
			handler = withTimeout(handler)
		}

		external.Handle(route.method+" "+externalAPIPrefix+route.path, handler)
	}

	external.HandleFunc("/", s.handleAPINotFound)

	return s.requireToken(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if path.Clean(p) != strings.TrimSuffix(p, "/") {
			s.handleAPINotFound(w, r)

			return
		}

		external.ServeHTTP(w, r)
	}))
}

func (*server) handleExternalScriptDocs(w http.ResponseWriter, r *http.Request) {
	handleScriptDocs(w, r)
}

func (s *server) requireJSONContentType(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := validateJSONContentType(r); err != nil {
			s.writeError(w, r, err)

			return
		}

		h.ServeHTTP(w, r)
	})
}

func (s *server) requireToken(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r.Header.Values("Authorization"))
		if token == "" {
			s.writeTokenUnauthorized(w, r)

			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		_, err := s.Tokens.Authenticate(ctx, token)
		cancel()
		if err != nil {
			var appErr *apperr.Error
			if errors.As(err, &appErr) && appErr.Code == apperr.CodeUnauthorized {
				s.writeTokenUnauthorized(w, r)
			} else {
				s.writeError(w, r, err)
			}

			return
		}

		h.ServeHTTP(w, r)
	})
}

func bearerToken(values []string) string {
	if len(values) != 1 {
		return ""
	}

	scheme, token, found := strings.Cut(values[0], " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}

	token = strings.TrimLeft(token, " ")
	if strings.ContainsFunc(token, unicode.IsSpace) {
		return ""
	}

	return token
}

func (s *server) writeTokenUnauthorized(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="Moonfeed"`)
	s.writeError(w, r, apitoken.ErrUnauthorized)
}
