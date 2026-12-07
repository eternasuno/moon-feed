package sandbox

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/andybalholm/cascadia"
	lua "github.com/arnodel/golua/runtime"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/eternasuno/moon-feed/internal/settings"
)

func (run *execution) luaSelect(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.CheckNArgs(2); err != nil {
		return nil, err
	}

	document, ok := c.Arg(0).TryString()
	css, cssOK := c.Arg(1).TryString()
	if !ok || !cssOK {
		return nil, errors.New("ctx.html.select requires html and css strings")
	}

	prop, fragment, err := selectOptions(c)
	if err != nil {
		return nil, err
	}

	if len(document) > settings.MaxBodyBytes {
		return failure(t, c, errHTMLTooLarge), nil
	}

	t.RequireCPU(1 + uint64(len(document))/16)
	values, err := evaluateSelector(run.ctx, t, document, css, prop, fragment)
	if ctxErr := run.ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}

	if err != nil {
		return failure(t, c, err), nil
	}

	return c.PushingNext1(t.Runtime, lua.TableValue(values)), nil
}

func selectOptions(c *lua.GoCont) (prop *string, fragment bool, err error) {
	args := c.Args()
	if len(args) >= 3 && !args[2].IsNil() {
		name, ok := args[2].TryString()
		if !ok {
			return nil, false, errors.New("ctx.html.select requires prop to be a string or nil")
		}

		prop = &name
	}

	if len(args) == 4 {
		fragment, err = selectFragmentOption(args[3])
	}

	return prop, fragment, err
}

func selectFragmentOption(arg lua.Value) (bool, error) {
	if arg.IsNil() {
		return false, nil
	}

	opts, ok := arg.TryTable()
	if !ok {
		return false, errors.New("ctx.html.select requires opts to be a table or nil")
	}

	var fragment bool
	for key, value, _ := opts.Next(lua.NilValue); !key.IsNil(); key, value, _ = opts.Next(key) {
		if name, _ := key.TryString(); name != "fragment" {
			return false, unknownSelectOption(key)
		}

		fragment, ok = value.TryBool()
		if !ok {
			return false, errors.New("ctx.html.select requires opts.fragment to be a boolean")
		}
	}

	return fragment, nil
}

func unknownSelectOption(key lua.Value) error {
	name, printable := key.ToString()
	if !printable && key.Type() != lua.BoolType {
		name = key.TypeName()
	}

	return fmt.Errorf("ctx.html.select requires only the fragment option; unknown option %q", name)
}

func evaluateSelector(ctx context.Context, t *lua.Thread, document, css string, prop *string, fragment bool) (*lua.Table, error) {
	selector, err := cascadia.ParseGroup(css)
	if err != nil {
		return nil, fmt.Errorf("invalid selector: %w", err)
	}

	root, err := parseSelectionHTML(document, fragment)
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}

	return selectElements(ctx, t, root, selector, prop)
}

func parseSelectionHTML(document string, fragment bool) (*html.Node, error) {
	reader := strings.NewReader(document)
	if !fragment {
		return html.Parse(reader)
	}

	container := &html.Node{Type: html.ElementNode, Data: "template", DataAtom: atom.Template}
	nodes, err := html.ParseFragment(reader, container)
	if err != nil {
		return nil, err
	}

	root := &html.Node{Type: html.DocumentNode}
	// ParseFragment detaches each returned node from its parsing root.
	for _, node := range nodes {
		root.AppendChild(node)
	}

	return root, nil
}

func selectElements(ctx context.Context, t *lua.Thread, root *html.Node, selector cascadia.SelectorGroup, prop *string) (*lua.Table, error) {
	values := t.NewTable()
	var index int64
	visited := 0
	for node := root.FirstChild; node != nil; node = nextHTMLNode(node, root, true) {
		visited++
		if err := chargeSelectionVisit(ctx, t, visited); err != nil {
			return nil, err
		}

		if node.Type != html.ElementNode || !selector.Match(node) {
			continue
		}

		t.RequireBytes(16)
		value, err := selectionValue(t, node, prop)
		if err != nil {
			return nil, err
		}

		index++
		t.SetTable(values, lua.IntValue(index), lua.StringValue(value))
	}

	return values, nil
}

func chargeSelectionVisit(ctx context.Context, t *lua.Thread, visited int) error {
	const visitBatch = 256
	if visited%visitBatch != 0 {
		return nil
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	t.RequireCPU(visitBatch)

	return nil
}

func nextHTMLNode(node, root *html.Node, descend bool) *html.Node {
	if descend && node.FirstChild != nil {
		return node.FirstChild
	}

	for ; node != root; node = node.Parent {
		if node.NextSibling != nil {
			return node.NextSibling
		}
	}

	return nil
}

func selectionValue(t *lua.Thread, node *html.Node, prop *string) (string, error) {
	out := meteredHTMLWriter{thread: t}
	switch {
	case prop == nil:
		if err := html.Render(&out, node); err != nil {
			return "", fmt.Errorf("render html: %w", err)
		}
	case *prop == "textContent":
		writeTextContent(&out, node)
	default:
		value := htmlAttribute(node, *prop)
		t.RequireBytes(len(value))

		return value, nil
	}

	return out.buffer.String(), nil
}

func writeTextContent(out *meteredHTMLWriter, root *html.Node) {
	for node := root; node != nil; node = nextHTMLNode(node, root, !isHTMLTemplate(node)) {
		if node.Type == html.TextNode {
			_, _ = out.WriteString(node.Data)
		}
	}
}

func isHTMLTemplate(node *html.Node) bool {
	return node.Type == html.ElementNode && node.Namespace == "" && node.DataAtom == atom.Template
}

func htmlAttribute(node *html.Node, name string) string {
	prefix, local, qualified := strings.Cut(name, ":")
	for _, attr := range node.Attr {
		if qualified && attr.Namespace == prefix && attr.Key == local && attr.Namespace != "" {
			return attr.Val
		}

		if attr.Namespace == "" && matchesHTMLAttributeKey(node, attr.Key, name, qualified) {
			return attr.Val
		}
	}

	return ""
}

func matchesHTMLAttributeKey(node *html.Node, key, name string, qualified bool) bool {
	if qualified || node.Namespace != "" {
		return key == name
	}

	return equalASCIIFold(key, name)
}

func equalASCIIFold(left, right string) bool {
	if len(left) != len(right) {
		return false
	}

	for i := range len(left) {
		if left[i] == right[i] {
			continue
		}

		a, b := left[i]|0x20, right[i]|0x20
		if a != b || a < 'a' || a > 'z' {
			return false
		}
	}

	return true
}

type meteredHTMLWriter struct {
	thread *lua.Thread
	buffer strings.Builder
}

func (w *meteredHTMLWriter) Write(value []byte) (int, error) {
	w.thread.RequireBytes(len(value))

	return w.buffer.Write(value)
}

func (w *meteredHTMLWriter) WriteString(value string) (int, error) {
	w.thread.RequireBytes(len(value))

	return w.buffer.WriteString(value)
}

func (w *meteredHTMLWriter) WriteByte(value byte) error {
	w.thread.RequireBytes(1)

	return w.buffer.WriteByte(value)
}
