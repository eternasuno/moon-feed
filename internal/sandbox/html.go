package sandbox

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"codeberg.org/readeck/go-readability/v2"
	lua "github.com/arnodel/golua/runtime"
	"github.com/microcosm-cc/bluemonday"

	"github.com/eternasuno/moon-feed/internal/luavalue"
	"github.com/eternasuno/moon-feed/internal/settings"
)

var contentPolicy = bluemonday.UGCPolicy()

var errHTMLTooLarge = errors.New("html too large")

func luaExtract(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.CheckNArgs(2); err != nil {
		return nil, err
	}

	document, ok := c.Arg(0).TryString()
	base, baseOK := c.Arg(1).TryString()
	if !ok || !baseOK {
		return nil, errors.New("ctx.extract requires html and base_url strings")
	}

	if len(document) > settings.MaxBodyBytes {
		return failure(t, c, errHTMLTooLarge), nil
	}

	t.RequireCPU(1 + uint64(len(document))/16)
	value, err := extract(document, base)
	if err != nil {
		return failure(t, c, err), nil
	}

	chargeLuaValue(t, value)

	return c.PushingNext1(t.Runtime, luavalue.ToLua(value)), nil
}

func extract(document, base string) (map[string]any, error) {
	pageURL, err := url.Parse(base)
	if err != nil || (pageURL.Scheme != "http" && pageURL.Scheme != "https") || pageURL.Host == "" {
		return nil, errors.New("base_url must be an absolute http or https URL")
	}

	article, err := readability.FromReader(strings.NewReader(document), pageURL)
	if err != nil {
		return nil, fmt.Errorf("extract: %w", err)
	}

	if article.Node == nil {
		return nil, errors.New("no readable content found")
	}

	var content, text strings.Builder
	if err := article.RenderHTML(&content); err != nil {
		return nil, fmt.Errorf("render content: %w", err)
	}

	if err := article.RenderText(&text); err != nil {
		return nil, fmt.Errorf("render text: %w", err)
	}

	value := map[string]any{
		"content": contentPolicy.Sanitize(content.String()), "text": strings.TrimSpace(text.String()),
	}
	optionalText(value, "title", nonEmpty(article.Title()))
	optionalText(value, "byline", nonEmpty(article.Byline()))

	return value, nil
}

func nonEmpty(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}
