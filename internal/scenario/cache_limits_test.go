package scenario

import (
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestCache_EachScriptUsesItsOwnCacheSizeLimit(t *testing.T) {
	f := newFixture(t)
	prefs := f.prefs.Get()
	prefs.DefaultCacheMiB = 2
	f.request(t, http.MethodPut, "/api/settings", prefs, http.StatusOK)
	const code = `
local first = string.rep("x", 768 * 1024 - 2)
local second = string.rep("y", 768 * 1024 - 2)
assert(ctx.cache("first", function() return first end) == first)
assert(ctx.cache("second", function() return second end) == second)
` + emptyChannel
	p := f.createScript(t, "P", code)
	q := f.createScript(t, "Q", code)
	f.patchScript(t, p, catalog.ScriptPatch{CacheMiB: catalog.Some(1)})
	f.runDue(t)
	f.published(t, p, "Empty")
	f.published(t, q, "Empty")

	first := `"` + strings.Repeat("x", 768*1024-2) + `"`
	second := `"` + strings.Repeat("y", 768*1024-2) + `"`
	for _, entry := range []struct{ name, id, key, want string }{
		{"P", p, "first", first},
		{"P", p, "second", ""},
		{"Q", q, "first", first},
		{"Q", q, "second", second},
	} {
		data, found, err := f.cache.LookupWithinLimit(t.Context(), entry.id, entry.key, math.MaxInt64)
		if err != nil {
			t.Fatalf("script %s cache key %q: %v", entry.name, entry.key, err)
		}

		if found != (entry.want != "") || string(data) != entry.want {
			t.Errorf("script %s cache key %q: present %t, %d bytes, want %d bytes with matching content",
				entry.name, entry.key, found, len(data), len(entry.want))
		}
	}
}
