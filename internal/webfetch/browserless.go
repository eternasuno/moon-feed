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
)

// unblockRequest asks Browserless /unblock for the page HTML only.
type unblockRequest struct {
	URL               string           `json:"url"`
	Content           bool             `json:"content"`
	Cookies           bool             `json:"cookies"`
	Screenshot        bool             `json:"screenshot"`
	BrowserWSEndpoint bool             `json:"browserWSEndpoint"`
	GotoOptions       *gotoOptions     `json:"gotoOptions,omitempty"`
	WaitForSelector   *waitForSelector `json:"waitForSelector,omitempty"`
	BestAttempt       bool             `json:"bestAttempt,omitempty"`
}

type gotoOptions struct {
	WaitUntil string `json:"waitUntil,omitempty"`
	Timeout   int64  `json:"timeout,omitempty"`
}

type waitForSelector struct {
	Selector string `json:"selector"`
	Visible  bool   `json:"visible,omitempty"`
	Timeout  int64  `json:"timeout,omitempty"`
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

	if c.Settings.BrowserlessEndpoint == "" {
		return "", errors.New("browserless not configured")
	}

	ctx, cancel := withFetchTimeout(ctx, req.Timeout)
	defer cancel()

	if !c.AllowPrivate {
		if err := netguard.CheckHost(ctx, target.Hostname()); err != nil {
			return "", err
		}
	}

	data, err := c.postUnblock(ctx, req)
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

// unblockPayload maps a validated request to the Browserless JSON body, omitting unset options.
func unblockPayload(req model.UnblockRequest) []byte {
	body := unblockRequest{URL: req.URL, Content: true, BestAttempt: req.BestAttempt}
	if nav := req.Goto; nav != nil && (nav.WaitUntil != "" || nav.Timeout > 0) {
		body.GotoOptions = &gotoOptions{WaitUntil: nav.WaitUntil, Timeout: nav.Timeout.Milliseconds()}
	}

	if wait := req.WaitSelector; wait != nil {
		body.WaitForSelector = &waitForSelector{
			Selector: wait.Selector, Visible: wait.Visible, Timeout: wait.Timeout.Milliseconds(),
		}
	}

	payload, _ := json.Marshal(body)

	return payload
}

// postUnblock sends the request and returns the capped body of a 2xx response.
func (c *Client) postUnblock(ctx context.Context, req model.UnblockRequest) ([]byte, error) {
	payload := unblockPayload(req)

	endpoint := strings.TrimRight(c.Settings.BrowserlessEndpoint, "/") + "/unblock"
	if req.Proxy != "" {
		endpoint += "?" + url.Values{"proxy": {req.Proxy}}.Encode()
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("invalid browserless endpoint")
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if c.Settings.BrowserlessToken != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.Settings.BrowserlessToken)
	}

	res, err := c.Browserless.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("browserless request failed: %w", netguard.StripURL(err))
	}

	defer func() { _ = res.Body.Close() }()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("browserless returned HTTP %d", res.StatusCode)
	}

	return readBody(res.Body)
}
