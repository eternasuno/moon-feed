package sandbox

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	lua "github.com/arnodel/golua/runtime"
	"golang.org/x/net/html"
)

func TestHTMLSelectOuterHTML(t *testing.T) {
	code := `
		local html = [[<ul><li><a href="/one?a=1&amp;b=2">One &amp; two</a></li>
			<li><a href="/two"><b>Two</b></a></li></ul>]]
		return { links = ctx.html.select(html, "ul li > a"),
			group = ctx.html.select("<b>B</b><a>A</a><b>C</b>", "a, b, b", "textContent"),
			contains = ctx.html.select(html, 'a:contains("One")', "textContent") }`
	assertSelectResult(t, code, map[string]any{
		"links":    []any{`<a href="/one?a=1&amp;b=2">One &amp; two</a>`, `<a href="/two"><b>Two</b></a>`},
		"group":    []any{"B", "A", "C"},
		"contains": []any{"One & two"},
	})
}

func TestHTMLSelectTextContent(t *testing.T) {
	code := `
		local html = [[<div> A &amp; <span>B</span><!-- no --><script> a < b </script>
			<style> i { color: red } </style><template>skip<b> also skip </b></template> end </div>]]
		return { text = ctx.html.select(html, "div", "textContent", nil),
			template = ctx.html.select(html, "template", "textContent"),
			caseSensitive = ctx.html.select(html, "span", "textcontent") }`
	assertSelectResult(t, code, map[string]any{
		"text":          []any{" A & B a < b \n\t\t\t i { color: red }  end "},
		"template":      []any{""},
		"caseSensitive": []any{""},
	})
}

func TestHTMLSelectTemplates(t *testing.T) {
	const source = `<div><template><b>inside</b></template><svg><template>x</template></svg></div>`
	document, err := html.Parse(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}

	var namespaces []string
	for node := range document.Descendants() {
		if node.Type == html.ElementNode && node.Data == "template" {
			namespaces = append(namespaces, node.Namespace)
		}
	}

	if !reflect.DeepEqual(namespaces, []string{"", "svg"}) {
		t.Fatalf("template namespaces = %q, want HTML and SVG", namespaces)
	}

	code := fmt.Sprintf(`local html = %q
		return { inside = ctx.html.select(html, "template > b", "textContent"),
			text = ctx.html.select(html, "div", "textContent") }`, source)
	assertSelectResult(t, code, map[string]any{
		"inside": []any{"inside"},
		"text":   []any{"x"},
	})
}

func TestHTMLSelectAttributes(t *testing.T) {
	code := `
		local html = [[<a href="/one?a=1&amp;b=2" xlink:href="literal" k="ascii"></a>
			<a></a><a href=""></a><svg viewBox="0 0 1 1"><use xlink:href="#id"/></svg>]]
		return { href = ctx.html.select(html, "a", "HREF"),
			viewBox = ctx.html.select(html, "svg", "viewBox"),
			wrongCase = ctx.html.select(html, "svg", "viewbox"),
			qualified = ctx.html.select(html, "a, use", "xlink:href"),
			qualifiedWrongCase = ctx.html.select(html, "a, use", "XLINK:HREF"),
			unqualified = ctx.html.select(html, "use", "href"),
			asciiOnly = ctx.html.select(html, "a[k]", "K") }`
	assertSelectResult(t, code, map[string]any{
		"href":               []any{"/one?a=1&b=2", "", ""},
		"viewBox":            []any{"0 0 1 1"},
		"wrongCase":          []any{""},
		"qualified":          []any{"literal", "", "", "#id"},
		"qualifiedWrongCase": []any{"", "", "", ""},
		"unqualified":        []any{""},
		"asciiOnly":          []any{""},
	})
}

func TestHTMLSelectForeignAttributes(t *testing.T) {
	code := `
		local html = [[<svg viewBox="0 0 1 1"><use xlink:href="#id"/></svg>
			<math><csymbol definitionURL="u"></csymbol></math>]]
		return { viewBoxSelector = ctx.html.select(html, "svg[viewBox]", "viewBox"),
			localKeySelector = ctx.html.select(html, "use[href]", "href"),
			mathAttribute = ctx.html.select(html, "csymbol", "definitionURL"),
			mathWrongCase = ctx.html.select(html, "csymbol", "definitionurl") }`
	assertSelectResult(t, code, map[string]any{
		"viewBoxSelector":  []any{},
		"localKeySelector": []any{""},
		"mathAttribute":    []any{"u"},
		"mathWrongCase":    []any{""},
	})
}

func TestHTMLSelectManyEmptyValues(t *testing.T) {
	code := `
		local matches = ctx.html.select(string.rep("<i></i>", 1001), "i", "data-missing")
		for i = 1, #matches do assert(matches[i] == "") end
		return { count = #matches }`
	assertSelectResult(t, code, map[string]any{"count": int64(1001)})
}

func TestHTMLSelectFragment(t *testing.T) {
	code := `
		local html = "<tr><td>A</td><td>B</td></tr>"
		return { cells = ctx.html.select(html, "td", "textContent", {fragment = true}),
			full = ctx.html.select(html, "td", nil, {fragment = false}),
			body = ctx.html.select("<div>X</div>", "body > div"),
			wrappers = ctx.html.select("<div>X</div>", "html, head, body", nil, {fragment = true}) }`
	assertSelectResult(t, code, map[string]any{
		"cells": []any{"A", "B"}, "full": []any{}, "body": []any{"<div>X</div>"}, "wrappers": []any{},
	})
}

func TestHTMLSelectFragmentRoundTrip(t *testing.T) {
	code := `
		local opts = {fragment = true}
		local row = ctx.html.select("<table><tr><td>A</td><td>B</td></tr></table>", "tr")[1]
		local mixed = "<div></div><tr><td>A</td></tr>"
		local function tags(html) return ctx.html.select(html, "div, tr, td", nil, opts) end
		return { cells = ctx.html.select(row, "td", nil, opts),
			mixedTags = tags(mixed),
			leadingNodes = tags("  <!-- c -->text<tr><td>A</td></tr>"),
			trailingDiv = tags("<tr><td>A</td></tr><div>D</div>"),
			strayCell = ctx.html.select("<tr><td>A</td></tr><td>B</td>", "tr", nil, opts) }`
	assertSelectResult(t, code, map[string]any{
		"cells":        []any{"<td>A</td>", "<td>B</td>"},
		"mixedTags":    []any{"<div></div>"},
		"leadingNodes": []any{"<tr><td>A</td></tr>", "<td>A</td>"},
		"trailingDiv":  []any{"<tr><td>A</td></tr>", "<td>A</td>", "<div>D</div>"},
		"strayCell":    []any{"<tr><td>A</td></tr>", "<tr><td>B</td></tr>"},
	})
}

func TestHTMLSelectFullDocument(t *testing.T) {
	code := `
		local html = [[<html><head><title>T</title></head><body class="b"><div>D</div></body></html>]]
		return { html = ctx.html.select(html, "html"),
			title = ctx.html.select(html, "head > title", "textContent"),
			bodyDiv = ctx.html.select(html, "body.b div", "textContent") }`
	assertSelectResult(t, code, map[string]any{
		"html":    []any{`<html><head><title>T</title></head><body class="b"><div>D</div></body></html>`},
		"title":   []any{"T"},
		"bodyDiv": []any{"D"},
	})
}

func TestHTMLInputCap(t *testing.T) {
	code := `
		local html = string.rep(" ", 5 * 1024 * 1024)
		local boundary = assert(ctx.html.select(html, "p"))
		html = html .. " "
		local selected, selectError = ctx.html.select(html, "p[")
		local extracted, extractError = ctx.extract(html, "https://example.test/")
		return { boundary = #boundary, selected = selected == nil, selectError = selectError,
			extracted = extracted == nil, extractError = extractError }`
	assertSelectResult(t, code, map[string]any{
		"boundary": int64(0), "selected": true, "extracted": true,
		"selectError": "html too large", "extractError": "html too large",
	})
}

func TestHTMLSelectInvalidSelector(t *testing.T) {
	code := `local selected, err = ctx.html.select("<p></p>", "p[")
		return { missing = selected == nil, err = err }`
	result := Run(t.Context(), code, nil, DefaultLimits)
	value, _ := result.Value.(map[string]any)
	message, _ := value["err"].(string)
	if result.Err != nil || value["missing"] != true || !strings.HasPrefix(message, "invalid selector: ") {
		t.Fatalf("Run = %+v, want nil and an invalid selector message", result)
	}
}

func TestHTMLSelectCascadiaSupport(t *testing.T) {
	const source = `<ul><li>One</li><li>Two</li></ul><div><a href="one.pdf">x</a><a href="two.txt">y</a></div><p>Alpha</p><p class="x">Beta</p>`
	cases := []struct {
		selector string
		want     []any
	}{
		{`li:nth-child(2)`, []any{"Two"}},
		{`div:has(a)`, []any{"xy"}},
		{`p:not(.x)`, []any{"Alpha"}},
		{`a:contains("x")`, []any{"x"}},
		{`p:matches(^A)`, []any{"Alpha"}},
		{`p:matches("^A")`, []any{}},
		{`[href#=(\.pdf$)]`, []any{"x"}},
		{`a:hover`, []any{}},
		{`:is(a)`, nil},
		{`:where(a)`, nil},
		{`a:any-link`, nil},
		{`p::before`, nil},
		{`a, p::before`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.selector, func(t *testing.T) {
			code := fmt.Sprintf(`local matches, err = ctx.html.select(%q, %q, "textContent")
				return { matches = matches, missing = matches == nil, err = err }`, source, tc.selector)
			if tc.want != nil {
				assertSelectResult(t, code, map[string]any{"matches": tc.want, "missing": false})
				return
			}

			result := Run(t.Context(), code, nil, DefaultLimits)
			value, _ := result.Value.(map[string]any)
			message, _ := value["err"].(string)
			if result.Err != nil || value["missing"] != true || !strings.HasPrefix(message, "invalid selector: ") {
				t.Fatalf("Run = %+v, want nil and an invalid selector message", result)
			}
		})
	}
}

func TestHTMLSelectRejectsInvalidArguments(t *testing.T) {
	cases := []struct{ args, message string }{
		{`"<p>x</p>"`, "2 arguments needed"},
		{`42, "p"`, "requires html and css strings"},
		{`"", 42`, "requires html and css strings"},
		{`"", "p", false`, "requires prop to be a string or nil"},
		{`"", "p", nil, 42`, "requires opts to be a table or nil"},
		{`"", "p", nil, {fragment = "yes"}`, "requires opts.fragment to be a boolean"},
		{`"", "p", nil, {unknown = true}`, `unknown option "unknown"`},
		{`"", "p", nil, {true}`, `unknown option "1"`},
		{`"", "p", nil, {[false] = true}`, `unknown option "false"`},
	}
	for _, tc := range cases {
		t.Run(tc.args, func(t *testing.T) {
			code := `ctx.html.select(` + tc.args + `) return {}`
			assertSelectError(t, Run(t.Context(), code, nil, DefaultLimits).Err, tc.message)
		})
	}
}

func TestHTMLSelectNestedMatchesExceedMemory(t *testing.T) {
	lim := DefaultLimits
	lim.Memory = 128 << 10
	// The HTML parser rejects inputs with more than 512 open elements.
	const setup = `local html = string.rep("<div>", 400) .. "x" .. string.rep("</div>", 400) `
	control := Run(t.Context(), setup+`local values = assert(ctx.html.select(html, "div", "id")) return { count = #values }`, nil, lim)
	if control.Err != nil || !reflect.DeepEqual(control.Value, map[string]any{"count": int64(400)}) {
		t.Fatalf("Run with attribute output = %+v", control)
	}

	code := setup + `ctx.html.select(html, "div") return {}`
	assertSelectError(t, Run(t.Context(), code, nil, lim).Err, "memory limit exceeded")
}

func TestHTMLSelectExceedsMemoryDuringRender(t *testing.T) {
	lim := DefaultLimits
	lim.Memory = 128 << 10
	const setup = `local html = "<p>" .. string.rep("&", 32000) .. "</p>" `
	control := Run(t.Context(), setup+`return {values = ctx.html.select(html, "p", "id")}`, nil, lim)
	if control.Err != nil || !reflect.DeepEqual(control.Value, map[string]any{"values": []any{""}}) {
		t.Fatalf("Run with attribute output = %+v", control)
	}

	code := setup + `ctx.html.select(html, "p") return {}`
	assertSelectError(t, Run(t.Context(), code, nil, lim).Err, "memory limit exceeded")
}

func TestMeteredHTMLWriterChargesBeforeAppend(t *testing.T) {
	cases := []struct {
		name   string
		append func(w *meteredHTMLWriter) error
	}{
		{"Write", func(w *meteredHTMLWriter) error { _, err := w.Write([]byte("bc")); return err }},
		{"WriteString", func(w *meteredHTMLWriter) error { _, err := w.WriteString("bc"); return err }},
		{"WriteByte", func(w *meteredHTMLWriter) error { return w.WriteByte('b') }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runtime, err := newRuntime("")
			if err != nil {
				t.Fatal(err)
			}
			defer runtime.Close(nil)

			writer := meteredHTMLWriter{thread: runtime.MainThread()}
			_, err = writer.thread.CallContext(lua.RuntimeContextDef{
				HardLimits: lua.RuntimeResources{Memory: 2},
			}, func() error {
				if err := writer.WriteByte('a'); err != nil {
					return err
				}

				return tc.append(&writer)
			})
			var termination lua.ContextTerminationError
			if !errors.As(err, &termination) || !strings.Contains(termination.Error(), "memory limit") {
				t.Fatalf("write error = %v, want memory quota termination", err)
			}

			if got := writer.buffer.String(); got != "a" {
				t.Fatalf("buffer after quota termination = %q, want %q", got, "a")
			}
		})
	}
}

func TestHTMLSelectStopsOnDeadline(t *testing.T) {
	ctx := &expiringSelectContext{Context: t.Context(), remaining: 4}
	code := `
		local matches = ctx.html.select(string.rep("<!-- skipped -->", 1001) .. "<i>x</i>", "i")
		ctx.log("selection completed")
		return { count = #matches }`
	host := &selectLogHost{}
	result := Run(ctx, code, host, DefaultLimits)
	assertSelectError(t, result.Err, "run deadline exceeded")
	if !errors.Is(result.Err, context.DeadlineExceeded) || len(host.logs) != 0 {
		t.Fatalf("Run = %+v, host logs = %q, want context deadline exceeded during selection", result, host.logs)
	}
}

type selectLogHost struct {
	Host
	logs []string
}

func (h *selectLogHost) Log(line string) { h.logs = append(h.logs, line) }

// Expire after execution starts and before the traversal completes.
type expiringSelectContext struct {
	context.Context
	remaining int
}

func (ctx *expiringSelectContext) Err() error {
	if ctx.remaining == 0 {
		return context.DeadlineExceeded
	}

	ctx.remaining--

	return nil
}

func assertSelectError(t *testing.T, err error, message string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), message) {
		t.Fatalf("error = %v, want %q", err, message)
	}
}

func assertSelectResult(t *testing.T, code string, want map[string]any) {
	t.Helper()
	result := Run(t.Context(), code, nil, DefaultLimits)
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
		t.Fatalf("Run = %+v, want %v", result, want)
	}
}
