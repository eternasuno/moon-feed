package webfetch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/netguard"
	"github.com/eternasuno/moon-feed/internal/settings"
)

// unblockRequest asks Browserless /unblock for the page HTML only.
type unblockRequest struct {
	URL               string `json:"url"`
	Content           bool   `json:"content"`
	Cookies           bool   `json:"cookies"`
	Screenshot        bool   `json:"screenshot"`
	BrowserWSEndpoint bool   `json:"browserWSEndpoint"`
}

type unblockResponse struct {
	Content *string `json:"content"`
}

// Unblock returns the page HTML rendered by Browserless /unblock. Only the submitted URL passes the
// egress policy; redirects and subresources loaded by the browser are outside Moonfeed's control.
func (c *Client) Unblock(ctx context.Context, req model.UnblockRequest) (string, error) {
	target, err := parseTarget(req.URL)
	if err != nil {
		return "", err
	}

	cfg := c.Settings.Get()
	if cfg.BrowserlessEndpoint == "" {
		return "", errors.New("browserless not configured")
	}

	ctx, cancel := withFetchTimeout(ctx, req.Timeout)
	defer cancel()

	if !c.AllowPrivate {
		if err := netguard.CheckHost(ctx, target.Hostname()); err != nil {
			return "", err
		}
	}

	data, err := c.postUnblock(ctx, req, cfg)
	if err != nil {
		return "", err
	}

	var body unblockResponse
	if err := json.Unmarshal(data, &body); err != nil {
		return "", errors.New("browserless returned an invalid response")
	}

	if body.Content == nil {
		return "", errors.New("browserless returned no content")
	}

	return *body.Content, nil
}

// postUnblock sends the request and returns the capped body of a 2xx response.
func (c *Client) postUnblock(ctx context.Context, req model.UnblockRequest, cfg settings.Settings) ([]byte, error) {
	payload, err := json.Marshal(unblockRequest{URL: req.URL, Content: true})
	if err != nil {
		return nil, fmt.Errorf("encode browserless request: %w", err)
	}

	endpoint := strings.TrimRight(cfg.BrowserlessEndpoint, "/") + "/unblock"
	if req.Proxy != "" {
		endpoint += "?" + url.Values{"proxy": {req.Proxy}}.Encode()
	}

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
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("browserless returned HTTP %d", res.StatusCode)
	}

	return readBody(res.Body)
}
