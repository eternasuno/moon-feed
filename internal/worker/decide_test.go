package worker

import (
	"bytes"
	"testing"

	"github.com/eternasuno/moon-feed/internal/model"
)

func TestChildHostOversizedDecision(t *testing.T) {
	var sent bytes.Buffer
	host := childHost{conn: childConn{w: &sent, r: bytes.NewReader(nil), limit: 32 << 20}}
	questions := []byte(`{"ad":{"type":"noul"}}`)
	req := model.DecisionRequest{
		State:     make([]byte, (16<<20)-len(questions)),
		Questions: questions,
		Model:     "m",
	}
	data, err := host.Decide(t.Context(), req)
	if data != nil || err == nil || err.Error() != "decision request too large" || sent.Len() != 0 {
		t.Fatalf("Decide = %q, %v, wrote %d bytes", data, err, sent.Len())
	}
}

func TestServeDecide(t *testing.T) {
	start := workerScript(workerChannel + `
		local answers = ctx.llm.decide("Post", {ad = {type = "noul"}})
		assert(answers.ad.noul == 0.25)
		return channel("article")
	`)
	req := model.DecisionRequest{State: []byte(`"Post"`), Questions: []byte(`{"ad":{"type":"noul"}}`)}
	result, _ := serveScript(t, start, nil, scriptedCall{
		call{Method: methodDecide, Decide: req},
		frame{Kind: kindReply, Reply: reply{Data: []byte(`{"ad":{"noul":0.25}}`)}},
	})
	assertWorkerRSS(t, result, 0, "<title>article</title>")
}
