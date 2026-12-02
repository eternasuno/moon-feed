package settings

import "strings"

const redacted = "[redacted]"

// Mask shows only the last four characters of a secret, or nothing for short secrets.
func Mask(secret string) string {
	runes := []rune(secret)
	switch {
	case len(runes) == 0:
		return ""
	case len(runes) <= 8:
		return "••••"
	default:
		return "••••" + string(runes[len(runes)-4:])
	}
}

// Redact replaces every configured secret in text before it is shown or stored.
func (s Settings) Redact(text string) string {
	if s.BrowserlessToken == "" {
		return text
	}

	return strings.ReplaceAll(text, s.BrowserlessToken, redacted)
}
