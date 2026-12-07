package sandbox

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/luavalue"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
)

func (run *execution) luaFetch(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.Check1Arg(); err != nil {
		return nil, err
	}

	req, err := fetchRequest(c.Arg(0), c.Arg(1))
	if err != nil {
		return nil, fmt.Errorf("ctx.fetch: %w", err)
	}

	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	res, err := run.host.Fetch(run.ctx, req)
	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	if err != nil {
		return failure(t, c, err), nil
	}

	headers := make(map[string]any, len(res.Headers))
	for name, value := range res.Headers {
		headers[name] = value
	}

	value := map[string]any{
		"status": int64(res.Status), "headers": headers, "body": res.Body, "url": res.URL,
	}
	chargeLuaValue(t, value)

	return c.PushingNext1(t.Runtime, luavalue.ToLua(value)), nil
}

// failure returns the ordinary-failure pair nil, message.
func failure(t *lua.Thread, c *lua.GoCont, err error) lua.Cont {
	message := err.Error()
	t.RequireBytes(len(message))

	return c.PushingNext(t.Runtime, lua.NilValue, lua.StringValue(message))
}

func fetchRequest(urlArg, optsArg lua.Value) (model.FetchRequest, error) {
	target, ok := urlArg.TryString()
	if !ok {
		return model.FetchRequest{}, errors.New("url must be a string")
	}

	req := model.FetchRequest{URL: target, Method: http.MethodGet}
	if err := readOptions(optsArg, func(name string, value lua.Value) error {
		return setFetchOption(&req, name, value)
	}); err != nil {
		return model.FetchRequest{}, err
	}

	return req, nil
}

func setFetchOption(req *model.FetchRequest, name string, value lua.Value) error {
	var ok bool
	switch name {
	case "method":
		req.Method, ok = value.TryString()
		req.Method = strings.ToUpper(req.Method)
		if ok && req.Method != http.MethodGet && req.Method != http.MethodPost && req.Method != http.MethodHead {
			return errors.New("method must be GET, POST or HEAD")
		}
	case "headers":
		req.Headers, ok = stringMap(value)
	case "body":
		req.Body, ok = value.TryString()
	case "timeout":
		var err error
		req.Timeout, err = timeoutOption(value)

		return err
	default:
		return fmt.Errorf("unknown option %q", name)
	}

	if !ok {
		return fmt.Errorf("invalid option %q", name)
	}

	return nil
}

func readOptions(arg lua.Value, setOption func(string, lua.Value) error) error {
	if arg.IsNil() {
		return nil
	}

	opts, ok := arg.TryTable()
	if !ok {
		return errors.New("options must be a table")
	}

	for key, value, _ := opts.Next(lua.NilValue); !key.IsNil(); key, value, _ = opts.Next(key) {
		name, _ := key.TryString()
		if err := setOption(name, value); err != nil {
			return err
		}
	}

	return nil
}

var errTimeoutRange = fmt.Errorf("timeout must be between %d and %d seconds",
	settings.MinFetchTimeoutSec, settings.MaxFetchTimeoutSec)

// timeoutOption reads a number of seconds within the fetch timeout bounds; numeric strings are rejected.
func timeoutOption(value lua.Value) (time.Duration, error) {
	seconds, ok := lua.ToFloat(value)
	if !ok || value.Type() == lua.StringType {
		return 0, errors.New(`invalid option "timeout"`)
	}

	// The negated form also rejects NaN.
	if !(seconds >= settings.MinFetchTimeoutSec && seconds <= settings.MaxFetchTimeoutSec) {
		return 0, errTimeoutRange
	}

	return time.Duration(seconds * float64(time.Second)), nil
}

func stringMap(value lua.Value) (map[string]string, bool) {
	table, ok := value.TryTable()
	if !ok {
		return nil, false
	}

	values := make(map[string]string)
	for key, item, _ := table.Next(lua.NilValue); !key.IsNil(); key, item, _ = table.Next(key) {
		name, nameOK := key.TryString()
		text, textOK := item.TryString()
		if !nameOK || !textOK {
			return nil, false
		}

		values[name] = text
	}

	return values, true
}
