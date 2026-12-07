// Package webfetch performs ctx.fetch requests directly and ctx.browserless.unblock requests through Browserless.
package webfetch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html/charset"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
)

// SettingsSource supplies the settings to use for each request.
type SettingsSource interface {
	Get() settings.Settings
}

// Client sends script requests. Direct must enforce the netguard egress policy;
// Browserless is a plain client for the admin-configured endpoint.
type Client struct {
	Direct, Browserless *http.Client
	Settings            SettingsSource
	AllowPrivate        bool
}

// Fetch sends req and returns the final response. Non-2xx responses are not errors.
func (c *Client) Fetch(ctx context.Context, req model.FetchRequest) (model.FetchResponse, error) {
	if _, err := parseTarget(req.URL); err != nil {
		return model.FetchResponse{}, err
	}

	ctx, cancel := withFetchTimeout(ctx, req.Timeout)
	defer cancel()

	return c.direct(ctx, req, c.Settings.Get())
}

func parseTarget(raw string) (*url.URL, error) {
	target, err := url.Parse(raw)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return nil, errors.New("url must be an absolute http or https URL")
	}

	return target, nil
}

// withFetchTimeout applies the request timeout, or the default fetch timeout when it is zero.
func withFetchTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		timeout = settings.FetchTimeout
	}

	return context.WithTimeout(ctx, timeout)
}

func (c *Client) direct(ctx context.Context, req model.FetchRequest, cfg settings.Settings) (model.FetchResponse, error) {
	var body io.Reader
	if req.Body != "" {
		body = strings.NewReader(req.Body)
	}

	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, body)
	if err != nil {
		return model.FetchResponse{}, errors.New("invalid request")
	}

	httpReq.Header.Set("User-Agent", cfg.UserAgent)
	for name, value := range req.Headers {
		httpReq.Header.Set(name, value)
	}

	res, err := c.Direct.Do(httpReq)
	if err != nil {
		return model.FetchResponse{}, fmt.Errorf("request failed: %w", unwrapURLError(err))
	}
	defer func() { _ = res.Body.Close() }()

	data, err := readBody(res.Body)
	if err != nil {
		return model.FetchResponse{}, err
	}

	headers := make(map[string]string, len(res.Header))
	for name, values := range res.Header {
		headers[strings.ToLower(name)] = strings.Join(values, ", ")
	}

	return model.FetchResponse{
		Status: res.StatusCode, Headers: headers, URL: res.Request.URL.String(),
		Body: decodeText(data, res.Header.Get("Content-Type")),
	}, nil
}

func readBody(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, settings.MaxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if len(data) > settings.MaxBodyBytes {
		return nil, fmt.Errorf("response exceeds %d bytes", settings.MaxBodyBytes)
	}

	return data, nil
}

// The client error includes the request URL, which can carry credentials.
func unwrapURLError(err error) error {
	var requestErr *url.Error
	if errors.As(err, &requestErr) {
		return requestErr.Err
	}

	return err
}

// decodeText converts textual bodies to UTF-8 from the declared, sniffed or default encoding.
func decodeText(data []byte, contentType string) string {
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}

	if !isText(contentType) {
		return string(data)
	}

	encoding, name, _ := charset.DetermineEncoding(data, contentType)
	if name == "utf-8" {
		return string(data)
	}

	decoded, err := encoding.NewDecoder().Bytes(data)
	if err != nil {
		return string(data)
	}

	return string(bytes.TrimPrefix(decoded, []byte("\uFEFF")))
}

func isText(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}

	switch {
	case strings.HasPrefix(mediaType, "text/"),
		strings.HasSuffix(mediaType, "+xml"), strings.HasSuffix(mediaType, "+json"):
		return true
	}

	switch mediaType {
	case "application/xml", "application/json", "application/javascript", "application/ecmascript":
		return true
	}

	return false
}
