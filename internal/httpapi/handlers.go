package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/scriptdocs"
	"github.com/eternasuno/moon-feed/internal/settings"
	"github.com/eternasuno/moon-feed/internal/source"
)

type feedResponse struct {
	feed.Feed
	FeedURL string `json:"feed_url"`
}

type processorResponse struct {
	Code string `json:"code"`
}

func (s *Server) feedResponse(f feed.Feed) feedResponse {
	return feedResponse{
		Feed:    f,
		FeedURL: s.Config.AppURL.JoinPath("feeds", f.ID+".xml").String(),
	}
}

func (s *Server) extendWriteDeadline(w http.ResponseWriter, r *http.Request) bool {
	controller := http.NewResponseController(w)
	if err := controller.SetWriteDeadline(time.Now().Add(160 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		s.writeError(w, r, err)

		return false
	}

	return true
}

func (s *Server) handleUpstreamInfo(w http.ResponseWriter, r *http.Request) {
	if !s.extendWriteDeadline(w, r) {
		return
	}

	var src source.Source
	if err := decodeJSON(w, r, &src, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	if err := source.Validate(src); err != nil {
		s.writeError(w, r, err)

		return
	}

	result, err := s.Reader.Read(r.Context(), src)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, result.Channel)
}

func (s *Server) handleListFeeds(w http.ResponseWriter, r *http.Request) {
	feeds, err := s.Feeds.List(r.Context())
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	response := make([]feedResponse, len(feeds))
	for i, f := range feeds {
		response[i] = s.feedResponse(f)
	}

	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleGetFeed(w http.ResponseWriter, r *http.Request) {
	f, err := s.Feeds.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, s.feedResponse(f))
}

func (s *Server) handleCreateFeed(w http.ResponseWriter, r *http.Request) {
	if !s.extendWriteDeadline(w, r) {
		return
	}

	var in feed.Input
	if err := decodeJSON(w, r, &in, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	if err := feed.ValidateInput(in, s.Settings.Get().Global); err != nil {
		s.writeError(w, r, err)

		return
	}

	ctx := r.Context()
	if _, err := s.Reader.Read(ctx, in.Source); err != nil {
		s.writeError(w, r, err)

		return
	}

	f, err := s.Feeds.Create(ctx, in)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	s.OnScheduleChanged()
	writeJSON(w, http.StatusCreated, s.feedResponse(f))
}

func (s *Server) handleUpdateFeed(w http.ResponseWriter, r *http.Request) {
	var in feed.Input
	if err := decodeJSON(w, r, &in, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	global := s.Settings.Get().Global
	if err := feed.ValidateInput(in, global); err != nil {
		s.writeError(w, r, err)

		return
	}

	f, err := s.Feeds.Update(r.Context(), r.PathValue("id"), in, global)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	s.OnScheduleChanged()
	writeJSON(w, http.StatusOK, s.feedResponse(f))
}

func (s *Server) handleDeleteFeed(w http.ResponseWriter, r *http.Request) {
	if err := s.Feeds.Delete(r.Context(), r.PathValue("id")); err != nil {
		s.writeError(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleFeedItems(w http.ResponseWriter, r *http.Request) {
	items, err := s.Feeds.Items(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleGetProcessor(w http.ResponseWriter, r *http.Request) {
	code, err := s.Feeds.Processor(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, processorResponse{Code: code})
}

func (s *Server) handleSaveProcessor(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code *string `json:"code"`
	}
	if err := decodeJSON(w, r, &in, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	if in.Code == nil {
		s.writeError(w, r, apperr.Validation("code", "must be a string"))

		return
	}

	code := *in.Code
	if code != "" {
		if err := s.Checker.Check(code); err != nil {
			s.writeError(w, r, err)

			return
		}
	}

	if err := s.Feeds.SaveProcessor(r.Context(), r.PathValue("id"), code); err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, processorResponse{Code: code})
}

func (s *Server) handleTrialSamples(w http.ResponseWriter, r *http.Request) {
	if !s.extendWriteDeadline(w, r) {
		return
	}

	items, err := s.Trial.Samples(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	if items == nil {
		items = []item.Item{}
	}

	writeJSON(w, http.StatusOK, struct {
		Items []item.Item `json:"items"`
	}{Items: items})
}

type trialRunRequest struct {
	Code *string    `json:"code"`
	Item *item.Item `json:"item"`
}

func (s *Server) handleTrialRun(w http.ResponseWriter, r *http.Request) {
	if !s.extendWriteDeadline(w, r) {
		return
	}

	const maxTrialBodyBytes = 16 << 20

	var in trialRunRequest
	if err := decodeJSON(w, r, &in, maxTrialBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	if in.Code == nil {
		s.writeError(w, r, apperr.Validation("code", "must be a string"))

		return
	}

	if in.Item == nil {
		s.writeError(w, r, apperr.Validation("item", "must be an object"))

		return
	}

	outcome, err := s.Trial.Run(r.Context(), r.PathValue("id"), *in.Code, *in.Item)
	if err != nil {
		s.writeError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, outcome)
}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Settings.Get())
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var v settings.Settings
	if err := decodeJSON(w, r, &v, maxBodyBytes); err != nil {
		s.writeError(w, r, err)

		return
	}

	if err := s.Settings.Save(r.Context(), v); err != nil {
		s.writeError(w, r, err)

		return
	}

	s.OnSettingsChanged()
	s.OnScheduleChanged()
	writeJSON(w, http.StatusOK, s.Settings.Get())
}

func (s *Server) handleScriptDocs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write(scriptdocs.Markdown())
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	s.writeError(w, r, apperr.ErrNotFound)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("ok"))
}
