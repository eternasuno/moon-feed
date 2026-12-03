package sandbox

import (
	"context"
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

func (run *execution) luaSelect(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.CheckNArgs(2); err != nil {
		return nil, err
	}

	document, ok := c.Arg(0).TryString()
	css, cssOK := c.Arg(1).TryString()
	if !ok || !cssOK {
		return nil, errors.New("ctx.html.select requires html and selector strings")
	}

	t.RequireCPU(1 + uint64(len(document))/16)
	elements, err := selectElements(run.ctx, t, document, css)
	if ctxErr := run.ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}

	if err != nil {
		return failure(t, c, err), nil
	}

	return c.PushingNext1(t.Runtime, lua.TableValue(elements)), nil
}

func selectElements(ctx context.Context, t *lua.Thread, document, css string) (*lua.Table, error) {
	matcher, err := cascadia.Compile(css)
	if err != nil {
		return nil, fmt.Errorf("invalid selector: %w", err)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(document))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	selection := doc.FindMatcher(matcher)
	elements := t.NewTable()
	for i := range selection.Nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		element, err := selectElement(t, selection.Eq(i))
		if err != nil {
			return nil, err
		}

		t.SetTable(elements, lua.IntValue(int64(i+1)), lua.TableValue(element))
	}

	return elements, nil
}

func selectElement(t *lua.Thread, element *goquery.Selection) (*lua.Table, error) {
	inner, err := element.Html()
	if err != nil {
		return nil, fmt.Errorf("render element: %w", err)
	}

	t.RequireBytes(len(inner))
	text := element.Text()
	t.RequireBytes(len(text))

	attrs := t.NewTable()
	for _, attr := range element.Get(0).Attr {
		key := lua.StringValue(attr.Key)
		if attrs.Get(key).IsNil() {
			t.RequireBytes(len(attr.Key) + len(attr.Val))
			t.SetTable(attrs, key, lua.StringValue(attr.Val))
		}
	}

	result := t.NewTable()
	t.SetTable(result, lua.StringValue("text"), lua.StringValue(text))
	t.SetTable(result, lua.StringValue("html"), lua.StringValue(inner))
	t.SetTable(result, lua.StringValue("attrs"), lua.TableValue(attrs))

	return result, nil
}
