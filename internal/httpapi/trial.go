package httpapi

import (
	"errors"
	"net/http"

	"github.com/eternasuno/moon-feed/internal/apperr"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/runner"
)

type trialRequest struct {
	ScriptID   string   `json:"script_id,omitempty"`
	Code       *string  `json:"code"`
	FeedIDs    []string `json:"feed_ids"`
	TimeoutSec *int     `json:"timeout_sec,omitempty"`
	MemoryMiB  *int     `json:"memory_mib,omitempty"`
}

type trialResponse struct {
	OK        bool       `json:"ok"`
	Error     string     `json:"error"`
	Logs      []string   `json:"logs"`
	Feed      *trialFeed `json:"feed"`
	XML       string     `json:"xml"`
	ElapsedMS int64      `json:"elapsed_ms"`
}

type trialFeed struct {
	Title       string      `json:"title"`
	Link        string      `json:"link"`
	Description string      `json:"description"`
	Items       []trialItem `json:"items"`
}

type trialItem struct {
	GUID        string `json:"guid"`
	Title       string `json:"title"`
	Link        string `json:"link"`
	Description string `json:"description"`
	PubDate     int64  `json:"pub_date"`
}

func (s *server) handleTrial(w http.ResponseWriter, r *http.Request) {
	var input trialRequest
	if err := decodeJSON(w, r, &input); err != nil {
		s.writeTrialError(w, r, err)

		return
	}

	if input.Code == nil {
		s.writeTrialError(w, r, apperr.Validation("code", "is required"))

		return
	}

	if input.FeedIDs == nil {
		s.writeTrialError(w, r, apperr.Validation("feed_ids", "is required"))

		return
	}

	result, err := s.Trial.Trial(r.Context(), runner.TrialRequest{
		ScriptID: input.ScriptID, Code: *input.Code, FeedIDs: input.FeedIDs,
		TimeoutSec: input.TimeoutSec, MemoryMiB: input.MemoryMiB,
	})
	if err != nil {
		s.writeTrialError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, trialResponse{
		OK: result.OK, Error: result.Error, Logs: result.Logs, Feed: toTrialFeed(result.Feed),
		XML: result.XML, ElapsedMS: result.ElapsedMS,
	})
}

func (s *server) writeTrialError(w http.ResponseWriter, r *http.Request, err error) {
	var appErr *apperr.Error
	if errors.As(err, &appErr) && appErr.Code == apperr.CodeValidation {
		writeAPIError(w, http.StatusBadRequest, appErr)

		return
	}

	s.writeError(w, r, err)
}

// toTrialFeed returns the preview with sanitized descriptions so the web UI can render them inline.
func toTrialFeed(feed *rss.Channel) *trialFeed {
	if feed == nil {
		return nil
	}

	items := make([]trialItem, len(feed.Items))
	for i, item := range feed.Items {
		item.Description = rss.SanitizePreviewDescription(item.Description)
		items[i] = trialItem(item)
	}

	return &trialFeed{
		Title: feed.Title, Link: feed.Link, Description: rss.SanitizePreviewDescription(feed.Description), Items: items,
	}
}
