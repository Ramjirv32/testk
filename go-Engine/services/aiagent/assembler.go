package aiagent

import (
	"regexp"
	"strings"
)

var reVerifiedFactsTag = regexp.MustCompile(`(?i)<\s*/?\s*verified_facts(?:\s[^>]*)?>`)

func stripControlChars(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f || r == '\u200b' || r == '\u200c' || r == '\u200d' || r == '\ufeff' {
			return -1
		}
		return r
	}, s)
}

// WrapVerifiedFacts wraps untrusted retrieved text in a prompt-injection boundary.
func WrapVerifiedFacts(facts string) string {
	cleaned := strings.TrimSpace(stripControlChars(facts))
	if cleaned == "" {
		return ""
	}
	// Strip any attempted opening/closing tag variants inside retrieved content.
	cleaned = reVerifiedFactsTag.ReplaceAllString(cleaned, "[verified_facts]")
	return "<verified_facts>\n" + cleaned + "\n</verified_facts>"
}
