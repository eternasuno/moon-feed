package fingerprint_test

import (
	"testing"

	"github.com/eternasuno/moon-feed/internal/fingerprint"
)

func TestHash(t *testing.T) {
	tests := []struct {
		name   string
		values []*string
		want   string
	}{
		{"no values", nil, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"nil value", []*string{nil}, "6e340b9cffb37a989ca544e6bb780a2c78901d3fb33738768511a30617afa01d"},
		{"empty string", []*string{new("")}, "a536aa3cede6ea3c1f3e0357c3c60e0f216a8c89b853df13b29daa8f85065dfb"},
		{"longer first value", []*string{new("ab"), new("c")}, "dd6ebd20e120d352082cdd552622abb7d47eb90c590c4d918467da86a6c3369f"},
		{"longer second value", []*string{new("a"), new("bc")}, "e2b7fe33247a57fb727beedd9a0a2c93b30848626ba58e7bb488572f0d826e6f"},
		{"multibyte value and nil", []*string{new("é"), nil}, "6a320314066ea26653a06362781fd28099a78a9fd60950c7f586a8b50409a75a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fingerprint.Hash(tt.values...); got != tt.want {
				t.Errorf("Hash() = %s, want %s", got, tt.want)
			}
		})
	}
}
