package sandbox

import (
	"errors"
	"fmt"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/model"
)

func (run *execution) luaUnblock(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.Check1Arg(); err != nil {
		return nil, err
	}

	req, err := unblockRequest(c.Arg(0), c.Arg(1))
	if err != nil {
		return nil, fmt.Errorf("ctx.browserless.unblock: %w", err)
	}

	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	html, err := run.host.Unblock(run.ctx, req)
	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	if err != nil {
		return failure(t, c, err), nil
	}

	t.RequireBytes(len(html))

	return c.PushingNext1(t.Runtime, lua.StringValue(html)), nil
}

func unblockRequest(urlArg, optsArg lua.Value) (model.UnblockRequest, error) {
	target, ok := urlArg.TryString()
	if !ok {
		return model.UnblockRequest{}, errors.New("url must be a string")
	}

	req := model.UnblockRequest{URL: target}
	if optsArg.IsNil() {
		return req, nil
	}

	opts, ok := optsArg.TryTable()
	if !ok {
		return model.UnblockRequest{}, errors.New("options must be a table")
	}

	for key, value, _ := opts.Next(lua.NilValue); !key.IsNil(); key, value, _ = opts.Next(key) {
		name, _ := key.TryString()
		if err := setUnblockOption(&req, name, value); err != nil {
			return model.UnblockRequest{}, err
		}
	}

	return req, nil
}

func setUnblockOption(req *model.UnblockRequest, name string, value lua.Value) error {
	var ok bool
	switch name {
	case "timeout":
		var err error
		req.Timeout, err = timeoutOption(value)

		return err
	case "proxy":
		req.Proxy, ok = value.TryString()
		if ok && req.Proxy != "residential" && req.Proxy != "datacenter" {
			return errors.New(`proxy must be "residential" or "datacenter"`)
		}
	default:
		return fmt.Errorf("unknown option %q", name)
	}

	if !ok {
		return fmt.Errorf("invalid option %q", name)
	}

	return nil
}
