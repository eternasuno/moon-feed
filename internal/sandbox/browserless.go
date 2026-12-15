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
		return nil, fmt.Errorf("ctx.http.unblock: %w", err)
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
	if err := readOptions(optsArg, func(name string, value lua.Value) error {
		return setUnblockOption(&req, name, value)
	}); err != nil {
		return model.UnblockRequest{}, err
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
	case "navigation":
		var err error
		req.Goto, err = gotoOption(value)

		return err
	case "wait_selector":
		var err error
		req.WaitSelector, err = waitSelectorOption(value)

		return err
	case "best_attempt":
		req.BestAttempt, ok = value.TryBool()
	default:
		return fmt.Errorf("unknown option %q", name)
	}

	if !ok {
		return fmt.Errorf("invalid option %q", name)
	}

	return nil
}

var gotoWaitUntil = map[string]bool{
	"load": true, "domcontentloaded": true, "networkidle0": true, "networkidle2": true,
}

func gotoOption(value lua.Value) (*model.GotoOptions, error) {
	if _, ok := value.TryTable(); !ok {
		return nil, errors.New(`invalid option "navigation"`)
	}

	var opts model.GotoOptions
	if err := readOptions(value, func(name string, field lua.Value) error {
		return setGotoOption(&opts, name, field)
	}); err != nil {
		return nil, err
	}

	return &opts, nil
}

func setGotoOption(opts *model.GotoOptions, name string, value lua.Value) error {
	var ok bool
	switch name {
	case "wait_until":
		opts.WaitUntil, ok = value.TryString()
		if ok && !gotoWaitUntil[opts.WaitUntil] {
			return errors.New(`navigation.wait_until must be "load", "domcontentloaded", "networkidle0" or "networkidle2"`)
		}
	case "timeout":
		var err error
		opts.Timeout, err = timeoutOption(value)
		if errors.Is(err, errTimeoutRange) {
			return fmt.Errorf("navigation.%w", err)
		}

		ok = err == nil
	default:
		return fmt.Errorf("unknown option %q", "navigation."+name)
	}

	if !ok {
		return fmt.Errorf("invalid option %q", "navigation."+name)
	}

	return nil
}

func waitSelectorOption(value lua.Value) (*model.WaitSelector, error) {
	if _, ok := value.TryTable(); !ok {
		return nil, errors.New(`invalid option "wait_selector"`)
	}

	var wait model.WaitSelector
	if err := readOptions(value, func(name string, field lua.Value) error {
		return setWaitSelectorOption(&wait, name, field)
	}); err != nil {
		return nil, err
	}

	if wait.Selector == "" {
		return nil, errors.New("wait_selector.selector must be a nonempty string")
	}

	return &wait, nil
}

func setWaitSelectorOption(wait *model.WaitSelector, name string, value lua.Value) error {
	var ok bool
	switch name {
	case "selector":
		wait.Selector, ok = value.TryString()
	case "visible":
		wait.Visible, ok = value.TryBool()
	case "timeout":
		var err error
		wait.Timeout, err = timeoutOption(value)
		if errors.Is(err, errTimeoutRange) {
			return fmt.Errorf("wait_selector.%w", err)
		}

		ok = err == nil
	default:
		return fmt.Errorf("unknown option %q", "wait_selector."+name)
	}

	if !ok {
		return fmt.Errorf("invalid option %q", "wait_selector."+name)
	}

	return nil
}
