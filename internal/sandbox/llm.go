package sandbox

import (
	"errors"
	"fmt"
	"strings"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/luavalue"
	"github.com/eternasuno/moon-feed/internal/model"
)

func (run *execution) luaLLM(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.Check1Arg(); err != nil {
		return nil, err
	}

	req, err := llmRequest(c.Arg(0), c.Arg(1))
	if err != nil {
		return nil, fmt.Errorf("ctx.llm: %w", err)
	}

	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	reply, err := run.host.LLM(run.ctx, req)
	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	if err != nil {
		return failure(t, c, err), nil
	}

	if !req.JSON {
		t.RequireBytes(len(reply))

		return c.PushingNext1(t.Runtime, lua.StringValue(reply)), nil
	}

	value, err := luavalue.Decode([]byte(stripCodeFence(reply)))
	if err != nil {
		return failure(t, c, fmt.Errorf("invalid JSON reply: %w", err)), nil
	}

	chargeLuaValue(t, value)

	return c.PushingNext1(t.Runtime, luavalue.ToLua(value)), nil
}

func llmRequest(promptArg, optsArg lua.Value) (model.LLMRequest, error) {
	prompt, ok := promptArg.TryString()
	if !ok {
		return model.LLMRequest{}, errors.New("prompt must be a string")
	}

	req := model.LLMRequest{Prompt: prompt}
	if optsArg.IsNil() {
		return req, nil
	}

	opts, ok := optsArg.TryTable()
	if !ok {
		return model.LLMRequest{}, errors.New("options must be a table")
	}

	for key, value, _ := opts.Next(lua.NilValue); !key.IsNil(); key, value, _ = opts.Next(key) {
		name, _ := key.TryString()
		if err := setLLMOption(&req, name, value); err != nil {
			return model.LLMRequest{}, err
		}
	}

	return req, nil
}

func setLLMOption(req *model.LLMRequest, name string, value lua.Value) error {
	var ok bool
	switch name {
	case "system":
		req.System, ok = value.TryString()
	case "model":
		req.Model, ok = value.TryString()
	case "max_tokens":
		var tokens int64
		tokens, ok = value.TryInt()
		ok = ok && tokens > 0 && tokens <= 1<<20
		req.MaxTokens = int(tokens)
	case "json":
		req.JSON, ok = value.TryBool()
	default:
		return fmt.Errorf("unknown option %q", name)
	}

	if !ok {
		return fmt.Errorf("invalid option %q", name)
	}

	return nil
}

// stripCodeFence removes a Markdown code fence that models often wrap JSON in.
func stripCodeFence(reply string) string {
	text := strings.TrimSpace(reply)
	if !strings.HasPrefix(text, "```") {
		return text
	}

	_, body, found := strings.Cut(text, "\n")
	if !found {
		return text
	}

	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(body), "```"))
}
