package sandbox

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"codeberg.org/readeck/go-readability/v2"
	"github.com/PuerkitoBio/goquery"
	"github.com/andybalholm/cascadia"
	lua "github.com/arnodel/golua/runtime"
	"github.com/microcosm-cc/bluemonday"

	"github.com/eternasuno/moon-feed/internal/luavalue"
)

const maxSelected = 1000

var contentPolicy = bluemonday.UGCPolicy()

func luaExtract(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.CheckNArgs(2); err != nil {
		return nil, err
	}

	document, ok := c.Arg(0).TryString()
	base, baseOK := c.Arg(1).TryString()
	if !ok || !baseOK {
		return nil, errors.New("ctx.extract requires html and base_url strings")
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

func luaSelect(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.CheckNArgs(2); err != nil {
		return nil, err
	}

	document, ok := c.Arg(0).TryString()
	css, cssOK := c.Arg(1).TryString()
	if !ok || !cssOK {
		return nil, errors.New("ctx.html.select requires html and selector strings")
	}

	t.RequireCPU(1 + uint64(len(document))/16)
	elements, err := selectElements(document, css)
	if err != nil {
		return failure(t, c, err), nil
	}

	chargeLuaValue(t, elements)

	return c.PushingNext1(t.Runtime, luavalue.ToLua(elements)), nil
}

func selectElements(document, css string) ([]any, error) {
	matcher, err := cascadia.Compile(css)
	if err != nil {
		return nil, fmt.Errorf("invalid selector: %w", err)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(document))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	selection := doc.FindMatcher(matcher)
	elements := make([]any, 0, min(selection.Length(), maxSelected))
	for i := range min(selection.Length(), maxSelected) {
		element := selection.Eq(i)
		inner, err := element.Html()
		if err != nil {
			return nil, fmt.Errorf("render element: %w", err)
		}

		attrs := make(map[string]any)
		for _, attr := range element.Get(0).Attr {
			if _, seen := attrs[attr.Key]; !seen {
				attrs[attr.Key] = attr.Val
			}
		}

		elements = append(elements, map[string]any{"text": element.Text(), "html": inner, "attrs": attrs})
	}

	return elements, nil
}
