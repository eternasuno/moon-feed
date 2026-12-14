package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/netguard"
	"github.com/eternasuno/moon-feed/internal/settings"
)

// Decide returns the raw answers object and usage for every dispatched call.
func (c *Client) Decide(ctx context.Context, req model.DecisionRequest) (answers []byte, usage model.LLMUsage, err error) {
	cfg := c.Settings.Get()
	defer func() {
		if err != nil {
			text := err.Error()
			if redacted := cfg.Redact(text); redacted != text {
				err = errors.New(redacted)
			}
		}
	}()

	if req.Model == "" {
		req.Model = cfg.DecisionModel
	}
	if cfg.DecisionURL == "" || cfg.DecisionAPIKey == "" || req.Model == "" {
		return nil, usage, errors.New("decision not configured")
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.LLMTimeoutSec)*time.Second)
	defer cancel()

	httpReq, err := newDecisionRequest(ctx, req, cfg)
	if err != nil {
		return nil, usage, err
	}

	usage.Model = req.Model
	res, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, usage, fmt.Errorf("decision request failed: %w", netguard.StripURL(err))
	}
	defer func() { _ = res.Body.Close() }()

	answers, err = readDecision(res, &usage, cfg.Redact)

	return answers, usage, err
}

func newDecisionRequest(ctx context.Context, req model.DecisionRequest, cfg settings.Settings) (*http.Request, error) {
	body, err := json.Marshal(struct {
		Model     string          `json:"model"`
		State     json.RawMessage `json:"state"`
		Questions json.RawMessage `json:"questions"`
	}{req.Model, req.State, req.Questions})
	if err != nil {
		return nil, fmt.Errorf("encode decision request: %w", err)
	}
	if len(body) > 16<<20 {
		return nil, errors.New("decision request too large")
	}

	r, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.DecisionURL, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("invalid decision URL")
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+cfg.DecisionAPIKey)

	return r, nil
}

func readDecision(res *http.Response, usage *model.LLMUsage, redact func(string) string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(res.Body, maxReplyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("decision request failed: %w", netguard.StripURL(err))
	}
	if len(data) > maxReplyBytes {
		return nil, fmt.Errorf("decision response exceeds %d bytes", maxReplyBytes)
	}

	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		fields = nil
	}
	var tokens struct {
		Input  *int64 `json:"input_tokens"`
		Output *int64 `json:"output_tokens"`
	}
	if json.Unmarshal(fields["usage"], &tokens) == nil {
		usage.InputTokens, usage.OutputTokens = tokens.Input, tokens.Output
	}

	message := decisionMessage(fields["error"])
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, decisionHTTPError(res.StatusCode, fields["detail"], message, redact)
	}
	if message != "" {
		return nil, fmt.Errorf("decision error: %s", message)
	}

	var answers map[string]json.RawMessage
	if json.Unmarshal(fields["answers"], &answers) != nil || answers == nil {
		return nil, errors.New("decision returned an invalid response")
	}

	return fields["answers"], nil
}

func decisionMessage(raw json.RawMessage) string {
	var envelope struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return ""
	}

	return envelope.Message
}

// decisionHTTPError redacts before truncating so a secret cut at the boundary cannot leak.
func decisionHTTPError(status int, detail json.RawMessage, fallback string, redact func(string) string) error {
	text := decisionDetail(detail)
	if text == "" {
		text = fallback
	}
	text = redact(text)
	if text == "" {
		return fmt.Errorf("decision returned HTTP %d", status)
	}
	if len(text) > 1000 {
		end := 1000
		for !utf8.RuneStart(text[end]) {
			end--
		}
		text = text[:end] + "…"
	}

	return fmt.Errorf("decision returned HTTP %d: %s", status, text)
}

func decisionDetail(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}

	var entries []struct {
		Loc []json.RawMessage `json:"loc"`
		Msg string            `json:"msg"`
	}
	if json.Unmarshal(raw, &entries) != nil {
		return decisionMessage(raw)
	}

	var messages []string
	for _, entry := range entries[:min(3, len(entries))] {
		if entry.Msg == "" {
			continue
		}
		var path []string
		for _, part := range entry.Loc {
			var name string
			if json.Unmarshal(part, &name) != nil {
				name = string(part)
			}
			path = append(path, name)
		}
		messages = append(messages, strings.Join(path, ".")+": "+entry.Msg)
	}

	return strings.Join(messages, "; ")
}
