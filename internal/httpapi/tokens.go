package httpapi

import (
	"context"
	"net/http"

	"github.com/eternasuno/moon-feed/internal/apidocs"
	"github.com/eternasuno/moon-feed/internal/apitoken"
)

type tokens interface {
	Create(context.Context, apitoken.CreateInput) (apitoken.Created, error)
	List(context.Context) ([]apitoken.Token, error)
	Delete(context.Context, string) error
	Authenticate(context.Context, string) (apitoken.Token, error)
}

func (s *server) handleListTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := s.Tokens.List(r.Context())
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, tokens)
}

func (s *server) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	var input apitoken.CreateInput
	if err := decodeJSON(w, r, &input); err != nil {
		s.writeError(w, r, err)

		return
	}

	created, err := s.Tokens.Create(r.Context(), input)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusCreated, created)
}

func (s *server) handleDeleteToken(w http.ResponseWriter, r *http.Request) {
	if err := s.Tokens.Delete(r.Context(), r.PathValue("id")); err != nil {
		s.writeError(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func handleAPIDocs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write(apidocs.Markdown())
}
