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

// secretCursor tracks the next occurrence of one secret.
type secretCursor struct {
	secret string
	next   int
}

func (c *secretCursor) advance(text string) {
	if i := strings.Index(text[c.next+1:], c.secret); i >= 0 {
		c.next += 1 + i
	} else {
		c.next = -1
	}
}

// Redact replaces every configured secret in text before it is shown or stored.
// Overlapping or adjacent matches collapse into one marker so no fragment of a
// longer secret survives a shorter one.
func (s Settings) Redact(text string) string {
	var cursors []secretCursor
	for _, secret := range [...]string{s.BrowserlessToken, s.LLMAPIKey, s.DecisionAPIKey, s.RSSAuthPassword} {
		if secret != "" {
			cursors = append(cursors, secretCursor{secret, strings.Index(text, secret)})
		}
	}

	var result strings.Builder
	written := 0
	for {
		start := earliestSecret(cursors)
		if start < 0 {
			break
		}

		result.WriteString(text[written:start])
		result.WriteString(redacted)
		written = spanEnd(cursors, text, start)
	}

	if written == 0 {
		return text
	}

	result.WriteString(text[written:])

	return result.String()
}

func earliestSecret(cursors []secretCursor) int {
	start := -1
	for _, c := range cursors {
		if c.next >= 0 && (start < 0 || c.next < start) {
			start = c.next
		}
	}

	return start
}

// spanEnd extends a match at start over every overlapping or adjacent match.
func spanEnd(cursors []secretCursor, text string, start int) int {
	end := start
	for extended := true; extended; {
		extended = false
		for i := range cursors {
			c := &cursors[i]
			for c.next >= 0 && c.next <= end {
				end = max(end, c.next+len(c.secret))
				c.advance(text)
				extended = true
			}
		}
	}

	return end
}
