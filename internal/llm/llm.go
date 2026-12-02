// Package llm calls an OpenAI-compatible chat API and tracks the daily token quota.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
)

const maxReplyBytes = 8 << 20

// Client sends chat completions to the configured endpoint with a plain HTTP client.
type Client struct {
	HTTP     *http.Client
	Settings *settings.Service
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []message       `json:"messages"`
	MaxTokens      int             `json:"max_tokens"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Chat returns the reply text and the tokens the API reported. Tokens may be
// positive even when err is set, for example when the reply has no choices.
func (c *Client) Chat(ctx context.Context, req model.LLMRequest) (reply string, tokens int64, err error) {
	cfg := c.Settings.Get()
	body, err := chatBody(req, cfg)
	if err != nil {
		return "", 0, err
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.LLMTimeoutSec)*time.Second)
	defer cancel()

	res, err := c.post(ctx, body, cfg)
	if err != nil {
		return "", 0, err
	}

	if res.Error != nil {
		return "", 0, fmt.Errorf("llm error: %s", res.Error.Message)
	}

	tokens = res.Usage.PromptTokens + res.Usage.CompletionTokens
	if len(res.Choices) == 0 {
		return "", tokens, errors.New("llm returned no choices")
	}

	return res.Choices[0].Message.Content, tokens, nil
}

func chatBody(req model.LLMRequest, cfg settings.Settings) ([]byte, error) {
	modelName := req.Model
	if modelName == "" {
		modelName = cfg.LLMModel
	}

	if cfg.LLMBaseURL == "" || cfg.LLMAPIKey == "" || modelName == "" {
		return nil, errors.New("llm not configured")
	}

	maxTokens := cfg.LLMDefaultMaxTokens
	if req.MaxTokens > 0 {
		maxTokens = min(req.MaxTokens, cfg.LLMMaxTokensCap)
	}

	chat := chatRequest{Model: modelName, MaxTokens: maxTokens}
	if req.System != "" {
		chat.Messages = append(chat.Messages, message{Role: "system", Content: req.System})
	}

	chat.Messages = append(chat.Messages, message{Role: "user", Content: req.Prompt})
	if req.JSON {
		chat.ResponseFormat = &responseFormat{Type: "json_object"}
	}

	return json.Marshal(chat)
}

func (c *Client) post(ctx context.Context, body []byte, cfg settings.Settings) (chatResponse, error) {
	endpoint := strings.TrimRight(cfg.LLMBaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return chatResponse{}, errors.New("invalid llm base URL")
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+cfg.LLMAPIKey)
	res, err := c.HTTP.Do(httpReq)
	if err != nil {
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			err = requestErr.Err
		}

		return chatResponse{}, fmt.Errorf("llm request failed: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(res.Body, maxReplyBytes+1))
	if err != nil {
		return chatResponse{}, fmt.Errorf("read llm response: %w", err)
	}

	if len(data) > maxReplyBytes {
		return chatResponse{}, fmt.Errorf("llm response exceeds %d bytes", maxReplyBytes)
	}

	return decodeReply(res.StatusCode, data)
}

func decodeReply(status int, data []byte) (chatResponse, error) {
	var reply chatResponse
	decodeErr := json.Unmarshal(data, &reply)
	if status < 200 || status >= 300 {
		if decodeErr == nil && reply.Error != nil && reply.Error.Message != "" {
			return chatResponse{}, fmt.Errorf("llm returned HTTP %d: %s", status, reply.Error.Message)
		}

		return chatResponse{}, fmt.Errorf("llm returned HTTP %d", status)
	}

	if decodeErr != nil {
		return chatResponse{}, errors.New("llm returned an invalid response")
	}

	return reply, nil
}
