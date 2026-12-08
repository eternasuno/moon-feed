package sandbox

import (
	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/luavalue"
	"github.com/eternasuno/moon-feed/internal/model"
)

func (run *execution) luaFeeds(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	if !run.feedsRead {
		run.feedsRead = true
		run.feeds, run.feedsErr = run.host.Feeds(run.ctx)
	}

	if run.feedsErr != nil {
		return nil, run.feedsErr
	}

	value := make([]any, len(run.feeds))
	for i, feed := range run.feeds {
		value[i] = feedValue(feed)
	}

	return pushValue(t, c, value)
}

func feedValue(feed model.FeedData) map[string]any {
	items := make([]any, len(feed.Items))
	for i, item := range feed.Items {
		value := map[string]any{"id": item.ID}
		optionalText(value, "title", item.Title)
		optionalText(value, "link", item.Link)
		optionalText(value, "description", item.Description)
		optionalText(value, "content", item.Content)
		if item.PubDate != nil {
			value["pub_date"] = *item.PubDate
		}

		items[i] = value
	}

	value := map[string]any{"id": feed.ID, "name": feed.Name, "url": feed.URL, "items": items}
	optionalText(value, "title", feed.Title)
	optionalText(value, "link", feed.Link)
	optionalText(value, "description", feed.Description)

	return value
}

func optionalText(fields map[string]any, key string, value *string) {
	if value != nil {
		fields[key] = *value
	}
}

func pushValue(t *lua.Thread, c *lua.GoCont, value any) (lua.Cont, error) {
	chargeLuaValue(t, value)

	return c.PushingNext1(t.Runtime, luavalue.ToLua(value)), nil
}

// ToLua uses unmetered, preallocated tables. Charge their headers, backing
// storage and strings before building them, allowing for capacity rounding.
func chargeLuaValue(t *lua.Thread, value any) {
	t.RequireCPU(1)
	switch v := value.(type) {
	case string:
		t.RequireBytes(len(v))
	case []any:
		t.RequireMem(lua.TableHeaderSize)
		t.RequireBytes(32 + 32*len(v))
		for _, item := range v {
			chargeLuaValue(t, item)
		}
	case map[string]any:
		t.RequireMem(lua.TableHeaderSize)
		t.RequireBytes(64 + 128*len(v))
		for key, item := range v {
			t.RequireBytes(len(key))
			chargeLuaValue(t, item)
		}
	}
}
