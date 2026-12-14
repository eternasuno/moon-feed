package settings_test

import (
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
