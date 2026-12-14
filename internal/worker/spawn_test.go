package worker

import (
	"strings"
	"testing"
)

func TestDiagnosticTailWrites(t *testing.T) {
	p := execProcess{}
	first := strings.Repeat("a", diagnosticLimit-2)
	for _, step := range []struct{ input, want string }{
		{"ab", "ab"},
		{first, "ab" + first},
		{"xyz", first[1:] + "xyz"},
		{"prefix" + strings.Repeat("b", diagnosticLimit), strings.Repeat("b", diagnosticLimit)},
	} {
		if n, err := p.stderr.Write([]byte(step.input)); n != len(step.input) || err != nil {
			t.Fatalf("Write returned %d, %v, want %d, nil", n, err, len(step.input))
		}

		if got := p.Diagnostics(); got != step.want {
			t.Fatalf("diagnostic tail differs after %d-byte write (got %d bytes, want %d)", len(step.input), len(got), len(step.want))
		}
	}
}
