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
	Code       string   `json:"code"`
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

func (s *Server) handleTrial(w http.ResponseWriter, r *http.Request) {
	var input trialRequest
	if err := decodeJSON(w, r, &input, maxBodyBytes); err != nil {
		s.writeTrialError(w, r, err)

		return
	}

	result, err := s.Trial.Trial(r.Context(), runner.TrialRequest(input))
	if err != nil {
		s.writeTrialError(w, r, err)

		return
	}

	writeJSON(w, http.StatusOK, trialResponse{
		OK: result.OK, Error: result.Error, Logs: result.Logs, Feed: toTrialFeed(result.Feed),
		XML: result.XML, ElapsedMS: result.ElapsedMS,
	})
}

func (s *Server) writeTrialError(w http.ResponseWriter, r *http.Request, err error) {
	var appErr *apperr.Error
	if errors.As(err, &appErr) && appErr.Code == apperr.CodeValidation {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: errorDetail{
			Code: appErr.Code, Message: appErr.Message, Field: appErr.Field,
		}})

		return
	}

	s.writeError(w, r, err)
}

// toTrialFeed returns the preview with sanitized descriptions so the web UI can render them inline.
func toTrialFeed(feed *rss.Channel) *trialFeed {
	if feed == nil {
		return nil
	}

	channel := rss.Preview(*feed)
	items := make([]trialItem, 0, len(channel.Items))
	for _, item := range channel.Items {
		items = append(items, trialItem(item))
	}

	return &trialFeed{Title: channel.Title, Link: channel.Link, Description: channel.Description, Items: items}
}
