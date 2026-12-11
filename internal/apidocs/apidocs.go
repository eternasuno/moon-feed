// Package apidocs embeds the external API skill shown on the Tokens page.
package apidocs

import _ "embed"

//go:embed apidocs.md
var markdown []byte

// Markdown returns the external API skill.
func Markdown() []byte { return markdown }
