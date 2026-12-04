package sandbox

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"codeberg.org/readeck/go-readability/v2"
	"github.com/antchfx/htmlquery"
	"github.com/antchfx/xpath"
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

func (run *execution) luaXPath(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.CheckNArgs(2); err != nil {
		return nil, err
	}

	document, ok := c.Arg(0).TryString()
	expression, expressionOK := c.Arg(1).TryString()
	if !ok || !expressionOK {
		return nil, errors.New("ctx.html.xpath requires html and expression strings")
	}

	t.RequireCPU(1 + uint64(len(document))/16)
	values, err := evaluateXPath(run.ctx, t, document, expression)
	if ctxErr := run.ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}

	if err != nil {
		return failure(t, c, err), nil
	}

	return c.PushingNext1(t.Runtime, lua.TableValue(values)), nil
}

func evaluateXPath(ctx context.Context, t *lua.Thread, document, expression string) (*lua.Table, error) {
	expr, err := xpath.Compile(expression)
	if err != nil {
		return nil, fmt.Errorf("invalid xpath: %w", err)
	}

	doc, err := htmlquery.Parse(strings.NewReader(document))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	result := expr.Evaluate(htmlquery.CreateXPathNavigator(doc))
	values := t.NewTable()
	nodes, ok := result.(*xpath.NodeIterator)
	if !ok {
		value := fmt.Sprint(result)
		t.RequireBytes(len(value))
		t.SetTable(values, lua.IntValue(1), lua.StringValue(value))

		return values, nil
	}

	for i := int64(1); nodes.MoveNext(); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		value := xpathNodeString(nodes.Current())
		t.RequireBytes(len(value))
		t.SetTable(values, lua.IntValue(i), lua.StringValue(value))
	}

	return values, nil
}

func xpathNodeString(nav xpath.NodeNavigator) string {
	if node, ok := nav.(*htmlquery.NodeNavigator); ok {
		switch node.NodeType() {
		case xpath.ElementNode, xpath.RootNode:
			return htmlquery.OutputHTML(node.Current(), true)
		}
	}

	return nav.Value()
}
