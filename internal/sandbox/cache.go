package sandbox

import (
	"errors"
	"fmt"
	"math"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/luavalue"
)

func (run *execution) luaCache(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.CheckNArgs(2); err != nil {
		return nil, err
	}

	key, ok := c.Arg(0).TryString()
	if !ok || len(key) == 0 || len(key) > 1024 {
		return nil, errors.New("ctx.cache key must be a non-empty string of at most 1 KiB")
	}

	fn := c.Arg(1)
	if _, ok := fn.TryCallable(); !ok {
		return nil, errors.New("ctx.cache requires a function")
	}

	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	data, found, err := run.host.CacheGet(run.ctx, key)
	if err != nil {
		run.cacheErr = err

		return nil, err
	}

	var value lua.Value
	if found {
		value, err = decodeCache(t, data)
	} else {
		value, err = run.computeCache(t, key, fn)
	}
	if err != nil {
		return nil, err
	}

	return c.PushingNext1(t.Runtime, value), nil
}

func (run *execution) computeCache(t *lua.Thread, key string, fn lua.Value) (lua.Value, error) {
	value, err := lua.Call1(t, fn)
	if err != nil || value.IsNil() {
		return value, err
	}

	budget := int(min(run.limits.Memory, uint64(math.MaxInt))) // #nosec G115 -- clamped to the int range.
	converted, err := luavalue.ToGo(value, budget)
	if errors.Is(err, luavalue.ErrTooLarge) {
		return value, nil
	}

	if err != nil {
		return lua.NilValue, fmt.Errorf("cache value: %w", err)
	}

	data, err := luavalue.Encode(converted)
	if err != nil {
		return lua.NilValue, fmt.Errorf("cache value: %w", err)
	}

	if err := run.ctx.Err(); err != nil {
		return lua.NilValue, err
	}

	stored, err := run.host.CachePut(run.ctx, key, data)
	if err != nil {
		run.cacheErr = err

		return lua.NilValue, err
	}

	if !stored {
		return value, nil
	}

	return decodeCache(t, data)
}

func decodeCache(t *lua.Thread, data []byte) (lua.Value, error) {
	value, err := luavalue.Decode(data)
	if err != nil {
		return lua.NilValue, fmt.Errorf("decode cache value: %w", err)
	}

	chargeLuaValue(t, value)

	return luavalue.ToLua(value), nil
}
