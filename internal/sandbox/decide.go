package sandbox

import (
	"errors"
	"fmt"

	lua "github.com/arnodel/golua/runtime"
	"github.com/eternasuno/moon-feed/internal/luavalue"
	"github.com/eternasuno/moon-feed/internal/model"
)

func (run *execution) luaDecide(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	req, err := decisionRequest(c, min(run.limits.Memory, 16<<20))
	if errors.Is(err, luavalue.ErrTooLarge) {
		return failure(t, c, errors.New("decision request too large")), nil
	}

	if err != nil {
		return nil, fmt.Errorf("ctx.llm.decide: %w", err)
	}

	size := len(req.State) + len(req.Questions)
	t.RequireCPU(1 + uint64(size)/16)
	t.RequireBytes(size)
	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	reply, err := run.host.Decide(run.ctx, req)
	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	if err != nil {
		return failure(t, c, err), nil
	}

	value, err := luavalue.Decode(reply)
	if err != nil {
		return failure(t, c, fmt.Errorf("invalid decision reply: %w", err)), nil
	}

	return pushValue(t, c, value)
}

func decisionRequest(c *lua.GoCont, budget uint64) (model.DecisionRequest, error) {
	var req model.DecisionRequest
	// Options are checked first so an invalid call fails before any costly conversion.
	if err := readOptions(c.Arg(2), func(name string, value lua.Value) error {
		return setDecisionOption(&req, name, value)
	}); err != nil {
		return req, err
	}

	state := c.Arg(0)
	if state.Type() != lua.StringType && state.Type() != lua.TableType {
		return req, errors.New("state must be a string or table")
	}

	converted, err := convertWithMemoryBudget(state, budget)
	if err != nil {
		return req, fmt.Errorf("state: %w", err)
	}

	req.State, err = luavalue.Encode(converted)
	if err != nil {
		return req, fmt.Errorf("state: %w", err)
	}

	if uint64(len(req.State)) >= budget {
		return req, luavalue.ErrTooLarge
	}

	req.Questions, err = decisionQuestions(c.Arg(1), budget-uint64(len(req.State)))

	return req, err
}

func setDecisionOption(req *model.DecisionRequest, name string, value lua.Value) error {
	if name != "model" {
		return fmt.Errorf("unknown option %q", name)
	}

	modelName, ok := value.TryString()
	if !ok || modelName == "" {
		return fmt.Errorf("invalid option %q", name)
	}

	req.Model = modelName

	return nil
}

func decisionQuestions(arg lua.Value, budget uint64) ([]byte, error) {
	invalid := errors.New("questions must be a non-empty table of named question tables")
	if arg.Type() != lua.TableType {
		return nil, invalid
	}

	converted, err := convertWithMemoryBudget(arg, budget)
	if err != nil {
		return nil, fmt.Errorf("questions: %w", err)
	}

	questions, ok := converted.(map[string]any)
	if !ok || len(questions) == 0 {
		return nil, invalid
	}

	for name, value := range questions {
		question, ok := value.(map[string]any)
		if name == "" || !ok || len(question) == 0 {
			return nil, invalid
		}
	}

	data, err := luavalue.Encode(questions)
	if err != nil {
		return nil, fmt.Errorf("questions: %w", err)
	}

	return data, nil
}
