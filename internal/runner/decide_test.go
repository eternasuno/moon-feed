package runner_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/runner"
)

const decide = `ctx.llm.decide("state", {keep={type="boolean"}})`

type fakeDecider struct {
	calls int
	usage model.LLMUsage
	err   error
}

func (d *fakeDecider) Decide(context.Context, model.DecisionRequest) ([]byte, model.LLMUsage, error) {
	d.calls++
	if d.err != nil {
		return nil, d.usage, d.err
	}

	return []byte(`{"keep":true}`), d.usage, nil
}

type recordedCall struct {
	scriptID string
	usage    model.LLMUsage
	err      error
}

type fakeLLMCalls struct {
	calls       []recordedCall
	limit       int64
	exceededErr error
	recordErr   error
}

func (s *fakeLLMCalls) Exceeded(context.Context) (bool, error) {
	var total int64
	for _, call := range s.calls {
		if call.usage.InputTokens != nil {
			total += *call.usage.InputTokens
		}

		if call.usage.OutputTokens != nil {
			total += *call.usage.OutputTokens
		}
	}

	return s.limit > 0 && total >= s.limit, s.exceededErr
}

func (s *fakeLLMCalls) Record(_ context.Context, id string, usage model.LLMUsage, err error) error {
	s.calls = append(s.calls, recordedCall{id, usage, err})

	return s.recordErr
}

func TestTrialGenerateAndDecideShareQuota(t *testing.T) {
	r, _, claim := fixture(t)
	store := &fakeLLMCalls{limit: 10}
	chat := model.LLMUsage{Model: "chat", InputTokens: new(int64(3))}
	decision := model.LLMUsage{Model: "decision", InputTokens: new(int64(5)), OutputTokens: new(int64(2))}
	d := &fakeDecider{usage: decision}
	r.LLMCalls = store
	r.Decider = d
	r.LLM = chatFunc(func(context.Context, model.LLMRequest) (string, model.LLMUsage, error) {
		return "reply", chat, nil
	})
	code := `assert(ctx.llm.generate("prompt") == "reply")
		local answers = ` + decide + `
		assert(answers.keep == true)
		ctx.log(` + decide + `)
		` + valid
	res, err := r.Trial(t.Context(), runner.TrialRequest{ScriptID: claim.ScriptID, Code: code})
	if err != nil || !res.OK {
		t.Fatalf("trial = %+v, error = %v", res, err)
	}

	if d.calls != 1 || !reflect.DeepEqual(res.Logs, []string{"nil daily token limit exceeded"}) {
		t.Errorf("decision calls = %d, logs = %q", d.calls, res.Logs)
	}

	want := []recordedCall{{claim.ScriptID, chat, nil}, {claim.ScriptID, decision, nil}}
	if !reflect.DeepEqual(store.calls, want) {
		t.Errorf("recorded calls = %+v, want %+v", store.calls, want)
	}
}

func TestRunRecordsOnlyDispatchedDecisionErrors(t *testing.T) {
	for _, tc := range []struct {
		message string
		usage   model.LLMUsage
	}{
		{"decision not configured", model.LLMUsage{}},
		{"decision returned HTTP 500", model.LLMUsage{Model: "decision", InputTokens: new(int64(4))}},
	} {
		t.Run(tc.message, func(t *testing.T) {
			r, _, claim := fixture(t)
			store := &fakeLLMCalls{}
			d := &fakeDecider{usage: tc.usage, err: errors.New(tc.message)}
			r.LLMCalls = store
			r.Decider = d
			claim.Code = `local answers, err = ` + decide + `
				assert(answers == nil and err == "` + tc.message + `")
				` + valid
			run(t, r, claim)
			if d.calls != 1 || output(t, r, claim.ScriptID) == "" {
				t.Fatalf("expected a published run with one decision, calls = %d", d.calls)
			}

			var want []recordedCall
			if tc.usage.Model != "" {
				want = []recordedCall{{claim.ScriptID, tc.usage, d.err}}
			}

			if !reflect.DeepEqual(store.calls, want) {
				t.Errorf("recorded calls = %+v, want %+v", store.calls, want)
			}
		})
	}
}

func TestRunDecisionDatabaseErrorsAreFatal(t *testing.T) {
	dbErr := errors.New("usage database failed")
	for _, tc := range []struct {
		name  string
		store *fakeLLMCalls
		calls int
	}{
		{"Exceeded", &fakeLLMCalls{exceededErr: dbErr}, 0},
		{"Record", &fakeLLMCalls{recordErr: dbErr}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _, claim := fixture(t)
			d := &fakeDecider{usage: model.LLMUsage{Model: "decision"}}
			r.LLMCalls = tc.store
			r.Decider = d
			claim.Code = decide + "\n" + valid
			if err := r.Run(t.Context(), claim); !errors.Is(err, dbErr) {
				t.Fatalf("Run error = %v, want %v", err, dbErr)
			}

			if d.calls != tc.calls || len(tc.store.calls) != tc.calls {
				t.Errorf("decision calls = %d, records = %d, want %d each", d.calls, len(tc.store.calls), tc.calls)
			}
		})
	}
}
