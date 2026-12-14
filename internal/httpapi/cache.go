package httpapi

import (
	"net/http"
	"strconv"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/cache"
)

func (s *server) handleListCache(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	query := cache.ListQuery{
		Prefix: params.Get("prefix"),
		After:  params.Get("after"),
		Limit:  cache.DefaultPageSize,
	}
	if raw := params.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil {
			s.writeError(w, r, apperr.Validation("limit", "must be an integer"))

			return
		}

		query.Limit = limit
	}

	page, err := s.Cache.List(r.Context(), r.PathValue("id"), query)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, page)
}

func (s *server) handleGetCacheEntry(w http.ResponseWriter, r *http.Request) {
	entry, err := s.Cache.Get(r.Context(), r.PathValue("id"), r.PathValue("entry_id"))
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, entry)
}

func (s *server) handleDeleteCacheEntries(w http.ResponseWriter, r *http.Request) {
	var input struct {
		EntryIDs []string `json:"entry_ids"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		s.writeError(w, r, err)

		return
	}

	deleted, err := s.Cache.DeleteEntries(r.Context(), r.PathValue("id"), input.EntryIDs)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, map[string]int64{"deleted": deleted})
}
