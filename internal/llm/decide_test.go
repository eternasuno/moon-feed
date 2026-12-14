package llm_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/llm"
	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/settings"
)

func decisionSettings(cfg *settings.Settings) {
	cfg.DecisionURL = "https://decision.example/v1/decide/"
	cfg.DecisionAPIKey = "decision-secret"
	cfg.DecisionModel = "decision-model"
}

func decisionRequest() model.DecisionRequest {
	return model.DecisionRequest{
		State:     []byte(`{"id":9007199254740993,"active":true}`),
		Questions: []byte(`{"x":{"type":"boolean","criteria":["a","b"]}}`),
	}
}

func TestDecideRequest(t *testing.T) {
	const answers = `{"x": true, "score": 1.00}`
	const reply = `{"answers":` + answers + `,"usage":{"input_tokens":12,"output_tokens":3}}`
	_, svc := newSettings(t, decisionSettings)
	for _, tc := range []struct{ name, override, want string }{
		{"settings", "", "decision-model"},
		{"override", "other", "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := decisionRequest()
			req.Model = tc.override
			transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodPost || r.URL.String() != "https://decision.example/v1/decide/" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
				}
				if r.Header.Get("Authorization") != "Bearer decision-secret" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("unexpected authorization or content type")
				}

				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if len(body) != 3 || string(body["model"]) != `"`+tc.want+`"` ||
					string(body["state"]) != string(req.State) || string(body["questions"]) != string(req.Questions) {
					t.Errorf("unexpected decision body: %s", body)
				}

				return respond(http.StatusCreated, reply)(r)
			})
			client := &llm.Client{Settings: svc, HTTP: &http.Client{Transport: transport}}
			got, usage, err := client.Decide(t.Context(), req)
			if err != nil || string(got) != answers || usage.Model != tc.want {
				t.Fatalf("Decide() = %s, %+v, %v", got, usage, err)
			}
			assertTokenCounts(t, usage, 12, 3)
		})
	}
}

func TestDecideBeforeDispatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*settings.Settings)
		want string
	}{
		{"missing URL", func(v *settings.Settings) { v.DecisionURL = "" }, "decision not configured"},
		{"missing key", func(v *settings.Settings) { v.DecisionAPIKey = "" }, "decision not configured"},
		{"missing model", func(v *settings.Settings) { v.DecisionModel = "" }, "decision not configured"},
		{"oversized body", nil, "decision request too large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, svc := newSettings(t, func(v *settings.Settings) {
				decisionSettings(v)
				if tc.edit != nil {
					tc.edit(v)
				}
			})
			req := decisionRequest()
			if tc.edit == nil {
				req.State = []byte(`"` + strings.Repeat("x", (16<<20)-32) + `"`)
			}
			transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
				t.Fatal("unexpected HTTP request")

				return nil, nil
			})
			client := &llm.Client{Settings: svc, HTTP: &http.Client{Transport: transport}}
			_, usage, err := client.Decide(t.Context(), req)
			if err == nil || err.Error() != tc.want || usage.Model != "" {
				t.Fatalf("Decide() usage = %+v, error = %v, want no model and %q", usage, err, tc.want)
			}
		})
	}
}

func TestDecideMissingUsage(t *testing.T) {
	_, svc := newSettings(t, decisionSettings)
	for _, reply := range []string{
		`{"answers":{}}`,
		`{"answers":{},"usage":null}`,
		`{"answers":{},"usage":{"input_tokens":null,"output_tokens":null}}`,
	} {
		client := &llm.Client{Settings: svc, HTTP: &http.Client{Transport: respond(200, reply)}}
		got, usage, err := client.Decide(t.Context(), decisionRequest())
		if err != nil || string(got) != "{}" || usage != (model.LLMUsage{Model: "decision-model"}) {
			t.Errorf("Decide() for %s = %s, %+v, %v", reply, got, usage, err)
		}
	}
}

func TestDecideFailures(t *testing.T) {
	const invalid = "decision returned an invalid response"
	const missing = `{"detail":[{"loc":["body","questions","x","criteria"],"msg":"Field required","type":"missing"}]}`
	const many = `{"detail":[{"loc":["body",0,"x"],"msg":"one"},{"loc":[1],"msg":"two"},
		{"loc":["items",12],"msg":"three"},{"loc":[3],"msg":"four"}]}`
	prefix := strings.Repeat("a", 999)
	failed := func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") }
	_, svc := newSettings(t, decisionSettings)
	for _, tc := range []struct {
		name      string
		transport roundTripFunc
		want      string
	}{
		{"missing answers", respond(200, `{}`), invalid},
		{"array answers", respond(200, `{"answers":[]}`), invalid},
		{"null answers", respond(200, `{"answers":null}`), invalid},
		{"non-JSON", respond(200, `oops`), invalid},
		{"error message", respond(200, `{"answers":{},"error":{"message":"failed"}}`), "decision error: failed"},
		{"detail string", respond(400, `{"detail":"bad","error":{"message":"other"}}`), "decision returned HTTP 400: bad"},
		{"missing field", respond(422, missing), "decision returned HTTP 422: body.questions.x.criteria: Field required"},
		{"first three", respond(422, many), "decision returned HTTP 422: body.0.x: one; 1: two; items.12: three"},
		{"detail object", respond(403, `{"detail":{"message":"denied"}}`), "decision returned HTTP 403: denied"},
		{"fallback", respond(429, `{"error":{"message":"slow down"}}`), "decision returned HTTP 429: slow down"},
		{"no text", respond(500, ``), "decision returned HTTP 500"},
		{"rune boundary", respond(400, `{"detail":"`+prefix+`界"}`), "decision returned HTTP 400: " + prefix + "…"},
		{"oversized reply", respond(200, strings.Repeat("x", (8<<20)+1)), "decision response exceeds 8388608 bytes"},
		{"transport", failed, "decision request failed: offline"},
		{"redaction", respond(401, `{"detail":"invalid decision-secret"}`), "decision returned HTTP 401: invalid [redacted]"},
		{
			"redaction before truncation", respond(400, `{"detail":"`+prefix[:995]+`decision-secret"}`),
			"decision returned HTTP 400: " + prefix[:995] + "[reda…",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &llm.Client{Settings: svc, HTTP: &http.Client{Transport: tc.transport}}
			req := decisionRequest()
			req.Model = "override"
			_, usage, err := client.Decide(t.Context(), req)
			if err == nil || err.Error() != tc.want || usage.Model != req.Model {
				t.Fatalf("Decide() usage = %+v, error = %v, want model %q and %q", usage, err, req.Model, tc.want)
			}
		})
	}
}

func TestDecideFailureUsage(t *testing.T) {
	_, svc := newSettings(t, decisionSettings)
	const reply = `{"error":{"message":"failed"},"usage":{"input_tokens":7,"output_tokens":0}}`
	want := model.LLMUsage{Model: "decision-model", InputTokens: new(int64(7)), OutputTokens: new(int64(0))}
	for _, status := range []int{200, 400} {
		client := &llm.Client{Settings: svc, HTTP: &http.Client{Transport: respond(status, reply)}}
		_, usage, err := client.Decide(t.Context(), decisionRequest())
		if err == nil || !reflect.DeepEqual(usage, want) {
			t.Errorf("Decide() for HTTP %d: usage = %+v, error = %v, want %+v and error", status, usage, err, want)
		}
	}
}
