package item

import (
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	htmltoken "golang.org/x/net/html"
)

var imageMediaType = regexp.MustCompile(`(?i)^image/[a-z0-9!#$&^_.+-]+(?:;[^,]*)?,`)

var itemHTML = newItemPolicy()

var textHTML = bluemonday.StrictPolicy().AddSpaceWhenStrippingTag(true)

func newItemPolicy() *bluemonday.Policy {
	policy := bluemonday.UGCPolicy()
	policy.AllowRelativeURLs(false)
	policy.AllowURLSchemeWithCustomPolicy("mailto", rejectURL)
	policy.AllowURLSchemeWithCustomPolicy("data", isImageData)
	policy.RequireNoFollowOnLinks(false)
	policy.AllowElements("figure", "figcaption", "picture")
	policy.AllowAttrs("srcset").OnElements("source", "img")
	policy.AllowAttrs("loading").OnElements("img")

	return policy
}

func rejectURL(*url.URL) bool { return false }

func isImageData(parsed *url.URL) bool {
	return imageMediaType.MatchString(parsed.Opaque)
}

// Sanitize filters the HTML in an item's description and content.
func Sanitize(it Item) Item {
	it.Description = sanitizeHTML(it.Description)
	it.Content = sanitizeHTML(it.Content)

	return it
}

func sanitizeHTML(markup string) string {
	clean := itemHTML.Sanitize(markup)
	tokens := htmltoken.NewTokenizer(strings.NewReader(clean))
	var output strings.Builder
	output.Grow(len(clean))
	for {
		switch tokens.Next() {
		case htmltoken.ErrorToken:
			return output.String()
		case htmltoken.StartTagToken, htmltoken.SelfClosingTagToken:
			output.WriteString(sanitizeTag(tokens.Token()).String())
		default:
			output.Write(tokens.Raw())
		}
	}
}

// Bluemonday leaves srcset untouched and ties noopener to target="_blank".
func sanitizeTag(token htmltoken.Token) htmltoken.Token {
	switch token.Data {
	case "a":
		token.Attr = append(token.Attr, htmltoken.Attribute{Key: "rel", Val: "noopener noreferrer"})
	case "img", "source":
		attrs := token.Attr[:0]
		for _, attr := range token.Attr {
			if attr.Key != "srcset" || validSrcset(attr.Val) {
				attrs = append(attrs, attr)
			}
		}

		token.Attr = attrs
	}

	return token
}

const htmlSpace = " \t\n\r\f"

func validSrcset(value string) bool {
	// URLs can contain commas (especially data URLs). In a srcset a URL
	// ends at ASCII whitespace, with trailing commas separating candidates.
	for rest := strings.TrimLeft(value, htmlSpace+","); rest != ""; {
		candidate, remaining := takeSrcsetURL(rest)
		address := strings.TrimRight(candidate, ",")
		if !validImageURL(address) {
			return false
		}

		if address == candidate {
			descriptors, next, _ := strings.Cut(remaining, ",")
			if strings.ContainsAny(descriptors, "()") {
				return false
			}

			remaining = next
		}

		rest = strings.TrimLeft(remaining, htmlSpace+",")
	}

	return true
}

func takeSrcsetURL(candidate string) (string, string) {
	if space := strings.IndexAny(candidate, htmlSpace); space >= 0 {
		return candidate[:space], candidate[space:]
	}

	return candidate, ""
}

func validImageURL(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}

	switch parsed.Scheme {
	case "http", "https":
		return parsed.Hostname() != ""
	case "data":
		return isImageData(parsed)
	default:
		return false
	}
}

// PlainText strips markup, collapses whitespace, and limits the result by runes.
func PlainText(markup string, maxRunes int) string {
	text := html.UnescapeString(textHTML.Sanitize(markup))

	return cutRunes(strings.Join(strings.Fields(text), " "), maxRunes)
}
