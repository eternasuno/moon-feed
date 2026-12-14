package settings_test

import (
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/settings"
)

func TestMask(t *testing.T) {
	cases := map[string]string{
		"":                 "",
		"12345678":         "••••",
		"secret-token-abc": "••••-abc",
		"令牌令牌令牌令牌末尾四字":     "••••末尾四字",
	}
	for secret, want := range cases {
		if got := settings.Mask(secret); got != want {
			t.Errorf("Mask(%q) = %q, want %q", secret, got, want)
		}
	}
}

func TestRedactOverlappingSecrets(t *testing.T) {
	cases := []struct {
		name, first, second, text, want string
	}{
		{"shorter first", "middle", "leftmiddleright", "a leftmiddleright b", "a [redacted] b"},
		{"longer first", "leftmiddleright", "middle", "a leftmiddleright b", "a [redacted] b"},
		{"partial overlap", "abc", "cde", "a abcde b", "a [redacted] b"},
		{"reverse partial overlap", "cde", "abc", "a abcde b", "a [redacted] b"},
		{"adjacent matches", "abc", "def", "abcdefabc", "[redacted]"},
		{"self overlap", "aba", "", "ababa ababa", "[redacted] [redacted]"},
		{"replacement text", "key", "redacted", "key", "[redacted]"},
		{"empty secrets", "", "", "abc", "abc"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			v := settings.Settings{BrowserlessToken: tt.first, LLMAPIKey: tt.second}
			if got := v.Redact(tt.text); got != tt.want {
				t.Errorf("Redact() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRedactLongRepetitiveInputUsesConstantMemory(t *testing.T) {
	v := settings.Settings{LLMAPIKey: "a", RSSAuthPassword: "never-present"}
	text := strings.Repeat("a", 1<<16) + "b"
	var got string
	allocs := testing.AllocsPerRun(5, func() { got = v.Redact(text) })
	if got != "[redacted]b" {
		t.Fatalf("Redact() = %q, want one merged marker", got)
	}

	if allocs > 4 {
		t.Errorf("Redact() allocated %.0f times per run, want at most 4", allocs)
	}
}

func TestRedact(t *testing.T) {
	v := settings.Defaults("test")
	if got := v.Redact("token tok-1"); got != "token tok-1" {
		t.Errorf("Redact without secrets = %q, want unchanged", got)
	}

	v.BrowserlessToken, v.LLMAPIKey = "tok-1", "key-2"
	if got := v.Redact("a tok-1 b tok-1 c key-2"); got != "a [redacted] b [redacted] c [redacted]" {
		t.Errorf("Redact() = %q, want every secret occurrence redacted", got)
	}

	v.DecisionAPIKey = "decision-key"
	if got := v.Redact("decision-key and decision-key"); got != "[redacted] and [redacted]" {
		t.Errorf("Redact() = %q, want both decision keys redacted", got)
	}

	v.RSSAuthUsername, v.RSSAuthPassword = "reader", "rss-test-password"
	if got := v.Redact("reader rss-test-password rss-test-password"); got != "reader [redacted] [redacted]" {
		t.Errorf("Redact() = %q, want reader and two redactions", got)
	}
}
