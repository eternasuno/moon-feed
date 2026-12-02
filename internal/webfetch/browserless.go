package webfetch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/netguard"
	"github.com/eternasuno/moon-feed/internal/settings"
)

type contentRequest struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"setExtraHTTPHeaders,omitempty"`
}

// render loads the page in Browserless. Only the submitted URL passes the egress
// policy; redirects and subresources loaded by the browser are outside Moonfeed's control.
func (c *Client) render(ctx context.Context, target *url.URL, req model.FetchRequest, cfg settings.Settings) (model.FetchResponse, error) {
	if cfg.BrowserlessEndpoint == "" {
		return model.FetchResponse{}, errors.New("browserless not configured")
	}

	if req.Method != http.MethodGet || req.Body != "" {
		return model.FetchResponse{}, errors.New("browser requests support only GET without a body")
	}

	if !c.AllowPrivate {
		if err := netguard.CheckHost(ctx, target.Hostname()); err != nil {
			return model.FetchResponse{}, err
		}
	}

	res, err := c.postContent(ctx, contentRequest{URL: req.URL, Headers: req.Headers}, cfg)
	if err != nil {
		return model.FetchResponse{}, err
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return model.FetchResponse{}, fmt.Errorf("browserless returned HTTP %d", res.StatusCode)
	}

	data, err := readBody(res.Body, cfg.MaxBodyBytes)
	if err != nil {
		return model.FetchResponse{}, err
	}

	return renderedPage(res.Header, req.URL, data), nil
}

// renderedPage reports the target's status and final URL from Browserless headers.
func renderedPage(header http.Header, requested string, data []byte) model.FetchResponse {
	contentType := header.Get("Content-Type")
	page := model.FetchResponse{
		Status: http.StatusOK, URL: requested, Body: decodeText(data, contentType),
		Headers: map[string]string{"content-type": contentType},
	}
	if status, err := strconv.Atoi(header.Get("X-Response-Code")); err == nil {
		page.Status = status
	}

	if final := header.Get("X-Response-URL"); final != "" {
		page.URL = final
	}

	return page
}

func (c *Client) postContent(ctx context.Context, body contentRequest, cfg settings.Settings) (*http.Response, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode browserless request: %w", err)
	}

	endpoint := strings.TrimRight(cfg.BrowserlessEndpoint, "/") + "/content"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("invalid browserless endpoint")
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if cfg.BrowserlessToken != "" {
		httpReq.Header.Set("Authorization", "Bearer "+cfg.BrowserlessToken)
	}

	res, err := c.Browserless.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("browserless request failed: %w", unwrapURLError(err))
	}

	return res, nil
}
