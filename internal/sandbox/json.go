package sandbox

import (
	"errors"
	"fmt"
	"math"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/luavalue"
	"github.com/eternasuno/moon-feed/internal/settings"
)

var errJSONTooLarge = errors.New("json too large")

func luaJSONDecode(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.Check1Arg(); err != nil {
		return nil, err
	}

	text, ok := c.Arg(0).TryString()
	if !ok {
		return nil, errors.New("ctx.json.decode requires a string")
	}

	if len(text) > settings.MaxBodyBytes {
		return failure(t, c, errJSONTooLarge), nil
	}

	t.RequireCPU(1 + uint64(len(text))/16)
	value, err := luavalue.Decode([]byte(text))
	if err != nil {
		return failure(t, c, fmt.Errorf("invalid JSON: %w", err)), nil
	}

	return pushValue(t, c, value)
}

func (run *execution) luaJSONEncode(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.Check1Arg(); err != nil {
		return nil, err
	}

	budget := int(min(run.limits.Memory, uint64(math.MaxInt))) // #nosec G115 -- clamped to the int range.
	converted, err := luavalue.ToGo(c.Arg(0), budget)
	if errors.Is(err, luavalue.ErrTooLarge) {
		return nil, errors.New("ctx.json.encode: value exceeds the memory limit")
	}

	if err != nil {
		return nil, fmt.Errorf("ctx.json.encode: %w", err)
	}

	data, err := luavalue.Encode(converted)
	if err != nil {
		return nil, fmt.Errorf("ctx.json.encode: %w", err)
	}

	t.RequireCPU(1 + uint64(len(data))/16)
	t.RequireBytes(len(data))

	return c.PushingNext1(t.Runtime, lua.StringValue(string(data))), nil
}
