// Package scriptdocs embeds the process script reference given to the
// user's LLM.
package scriptdocs

import _ "embed"

//go:embed scriptdocs.md
var markdown []byte

// Markdown returns the script reference.
func Markdown() []byte { return markdown }
