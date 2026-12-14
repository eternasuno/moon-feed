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
	"strings"
	"time"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/netguard"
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
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type chatResponse struct {
	chatResponseBody
	Usage *tokenCounts `json:"usage"`
}

type chatResponseBody struct {
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type tokenCounts struct {
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
}

func redactErr(cfg settings.Settings, err *error) {
	if *err == nil {
		return
	}

	text := (*err).Error()
	if redacted := cfg.Redact(text); redacted != text {
		*err = errors.New(redacted)
	}
}

// Chat returns the reply and usage of a dispatched request, even when the reply fails.
func (c *Client) Chat(ctx context.Context, req model.LLMRequest) (reply string, usage model.LLMUsage, err error) {
	cfg := c.Settings.Get()
	defer redactErr(cfg, &err)

	if cfg.LLMBaseURL == "" || cfg.LLMAPIKey == "" || strings.TrimSpace(cfg.LLMModel) == "" {
		return "", usage, errors.New("llm not configured")
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.LLMTimeoutSec)*time.Second)
	defer cancel()

	httpReq, err := newChatRequest(ctx, req, cfg)
	if err != nil {
		return "", usage, err
	}

	res, err := c.post(httpReq)
	usage.Model = cfg.LLMModel
	if res.Usage != nil {
		usage.InputTokens = &res.Usage.PromptTokens
		usage.OutputTokens = &res.Usage.CompletionTokens
	}

	if err != nil {
		return "", usage, err
	}

	return res.Choices[0].Message.Content, usage, nil
}

func newChatRequest(ctx context.Context, req model.LLMRequest, cfg settings.Settings) (*http.Request, error) {
	chat := chatRequest{Model: cfg.LLMModel}
	if req.System != "" {
		chat.Messages = append(chat.Messages, message{Role: "system", Content: req.System})
	}

	chat.Messages = append(chat.Messages, message{Role: "user", Content: req.Prompt})
	if req.JSON {
		chat.ResponseFormat = &responseFormat{Type: "json_object"}
	}

	body, _ := json.Marshal(chat)

	endpoint := strings.TrimRight(cfg.LLMBaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("invalid llm base URL")
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+cfg.LLMAPIKey)

	return httpReq, nil
}

func (c *Client) post(httpReq *http.Request) (chatResponse, error) {
	res, err := c.HTTP.Do(httpReq)
	if err != nil {
		return chatResponse{}, fmt.Errorf("llm request failed: %w", netguard.StripURL(err))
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
	if decodeErr != nil {
		var reported struct {
			Usage *tokenCounts `json:"usage"`
		}
		reply.Usage = nil
		if err := json.Unmarshal(data, &reported); err == nil {
			reply.Usage = reported.Usage
		}
	}

	if status < 200 || status >= 300 {
		return reply, httpReplyError(status, data, reply.chatResponseBody, decodeErr)
	}

	if decodeErr != nil {
		return reply, errors.New("llm returned an invalid response")
	}

	if reply.Error != nil {
		return reply, fmt.Errorf("llm error: %s", reply.Error.Message)
	}

	if len(reply.Choices) == 0 {
		return reply, errors.New("llm returned no choices")
	}

	return reply, nil
}

func httpReplyError(status int, data []byte, body chatResponseBody, decodeErr error) error {
	if decodeErr != nil {
		body = chatResponseBody{}
		decodeErr = json.Unmarshal(data, &body)
	}

	if decodeErr == nil && body.Error != nil && body.Error.Message != "" {
		return fmt.Errorf("llm returned HTTP %d: %s", status, body.Error.Message)
	}

	return fmt.Errorf("llm returned HTTP %d", status)
}
