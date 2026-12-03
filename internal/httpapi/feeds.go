package httpapi

import (
	"net/http"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func (s *Server) handleListFeeds(w http.ResponseWriter, r *http.Request) {
	feeds, err := s.Feeds.ListFeeds(r.Context())
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, feeds)
}

func (s *Server) handleGetFeed(w http.ResponseWriter, r *http.Request) {
	feed, err := s.Feeds.GetFeed(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, feed)
}

func (s *Server) handleCreateFeed(w http.ResponseWriter, r *http.Request) {
	var input catalog.FeedInput
	if err := decodeJSON(w, r, &input, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	feed, err := s.Feeds.CreateFeed(r.Context(), input)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusCreated, feed)
}

func (s *Server) handleUpdateFeed(w http.ResponseWriter, r *http.Request) {
	var input catalog.FeedPatch
	if err := decodeJSON(w, r, &input, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	feed, err := s.Feeds.UpdateFeed(r.Context(), r.PathValue("id"), input)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, feed)
}

func (s *Server) handleDeleteFeed(w http.ResponseWriter, r *http.Request) {
	if err := s.Feeds.DeleteFeed(r.Context(), r.PathValue("id")); err != nil {
		s.writeError(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}
