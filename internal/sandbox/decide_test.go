package sandbox_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/sandbox"
)

func TestDecideRequestsAndAnswers(t *testing.T) {
	var seen []model.DecisionRequest
	host := &fakeHost{decide: func(_ context.Context, req model.DecisionRequest) ([]byte, error) {
		seen = append(seen, req)

		return []byte(`{"ad":{"noul":0.25},"quality":{"probabilities":{"0":0.75,"1":0.25}}}`), nil
	}}
	code := `
		local questions = {
			ad = {type = "noul", instructions = "An ad?"},
			topic = {type = "choice", criteria = {art = "Art", tech = "Tech"}},
			quality = {type = "score", criteria = {"low", "high"}}
		}
		local answers, err = ctx.llm.decide('a "quote"', questions, {model = "custom"})
		assert(err == nil and answers.quality.probabilities[0] == nil)
		ctx.llm.decide({title = "Post"}, questions)
		ctx.llm.decide({"a", 2}, questions)
		return {ad = answers.ad.noul, low = answers.quality.probabilities["0"]}`
	result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
	if result.Err != nil || !reflect.DeepEqual(result.Value, map[string]any{"ad": 0.25, "low": 0.75}) {
		t.Fatalf("Run = %+v", result)
	}

	questions := []byte(`{"ad":{"instructions":"An ad?","type":"noul"},` +
		`"quality":{"criteria":["low","high"],"type":"score"},` +
		`"topic":{"criteria":{"art":"Art","tech":"Tech"},"type":"choice"}}`)
	want := []model.DecisionRequest{
		{State: []byte(`"a \"quote\""`), Questions: questions, Model: "custom"},
		{State: []byte(`{"title":"Post"}`), Questions: questions},
		{State: []byte(`["a",2]`), Questions: questions},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("requests = %q, want %q", seen, want)
	}
}

func TestDecideRejectsInvalidArguments(t *testing.T) {
	const state = "state must be a string or table"
	const questions = "questions must be a non-empty table of named question tables"
	cases := map[string]string{
		`nil, q`:                state,
		`1, q`:                  state,
		`{1, x = true}, q`:      "state: $: mixed keys",
		`{[2] = true}, q`:       "state: [1]: sparse array",
		`{x = 0/0}, q`:          "state: .x: non-finite float",
		`"x", false`:            questions,
		`"x", {}`:               questions,
		`"x", {q.ad}`:           questions,
		`"x", {[""] = q.ad}`:    questions,
		`"x", {ad = "ad"}`:      questions,
		`"x", {ad = {}}`:        questions,
		`"x", {ad = {"ad"}}`:    questions,
		`"x", {ad = {x = 0/0}}`: "questions: .ad.x: non-finite float",
		`"x", q, {x = true}`:    `unknown option "x"`,
		`"x", q, {model = ""}`:  `invalid option "model"`,
		`"x", q, {model = 1}`:   `invalid option "model"`,
	}
	for args, want := range cases {
		t.Run(args, func(t *testing.T) {
			code := `local q = {ad = {type = "noul"}} ctx.llm.decide(` + args + `) return {}`
			result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
			assertError(t, result.Err, "ctx.llm.decide: "+want)
		})
	}
}

func TestDecideConversionBudget(t *testing.T) {
	limits := sandbox.DefaultLimits
	limits.Memory = 64 << 10
	for _, args := range []string{`original, {ad = {type = "noul"}}`, `"x", {ad = {criteria = original}}`} {
		t.Run(args, func(t *testing.T) {
			code := sharedTableOverBudget + `
				local value, err = ctx.llm.decide(` + args + `)
				return {missing = value == nil, err = err}`
			result := sandbox.Run(t.Context(), code, &fakeHost{}, limits)
			want := map[string]any{"missing": true, "err": "decision request too large"}
			if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
				t.Fatalf("Run = %+v, want %v", result, want)
			}
		})
	}
}

func TestDecideChecksOptionsBeforeConversion(t *testing.T) {
	limits := sandbox.DefaultLimits
	limits.Memory = 64 << 10
	code := sharedTableOverBudget + `ctx.llm.decide(original, {ad = {type = "noul"}}, {x = true}) return {}`
	result := sandbox.Run(t.Context(), code, &fakeHost{}, limits)
	assertError(t, result.Err, `ctx.llm.decide: unknown option "x"`)
}

func TestDecideFailures(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		err         error
	}{
		{"host error", "", errors.New("decision not configured")},
		{"invalid JSON", "not json", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := &fakeHost{decide: func(context.Context, model.DecisionRequest) ([]byte, error) {
				return []byte(tc.reply), tc.err
			}}
			code := `local value, err = ctx.llm.decide("x", {ad = {type = "noul"}})
				return {missing = value == nil, err = err}`
			result := sandbox.Run(t.Context(), code, host, sandbox.DefaultLimits)
			value, _ := result.Value.(map[string]any)
			message, _ := value["err"].(string)
			if result.Err != nil || value["missing"] != true {
				t.Fatalf("Run = %+v", result)
			}

			if tc.err != nil {
				if message != tc.err.Error() {
					t.Errorf("message = %q, want %q", message, tc.err)
				}
			} else if detail, ok := strings.CutPrefix(message, "invalid decision reply: "); !ok || detail == "" {
				t.Errorf("unexpected decode error %q", message)
			}
		})
	}
}

func TestDecideCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	host := &fakeHost{decide: func(context.Context, model.DecisionRequest) ([]byte, error) {
		cancel()

		return []byte(`{"ad":{"noul":0.25}}`), nil
	}}
	result := sandbox.Run(ctx, `return ctx.llm.decide("x", {ad = {type = "noul"}})`, host, sandbox.DefaultLimits)
	if !errors.Is(result.Err, context.Canceled) {
		t.Fatalf("Run = %+v, want cancellation", result)
	}
}
