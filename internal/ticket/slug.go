package ticket

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Slug is the filename-safe form of a title, frozen into the Ticket id at creation.
func Slug(title string) string {
	var b strings.Builder
	hyphen := false
	for _, r := range norm.NFKD.String(title) {
		if unicode.Is(unicode.Mn, r) || isApostrophe(r) {
			continue
		}
		r = unicode.ToLower(r)
		if r <= unicode.MaxASCII && (r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
			hyphen = false
			continue
		}
		if !hyphen && b.Len() > 0 {
			b.WriteByte('-')
			hyphen = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 32 {
		next := s[32]
		s = s[:32]
		if next >= 'a' && next <= 'z' || next >= '0' && next <= '9' {
			if i := strings.LastIndexByte(s, '-'); i > 0 {
				s = s[:i]
			}
		}
		s = strings.Trim(s, "-")
	}
	if s == "" {
		return "ticket"
	}
	return s
}

func isApostrophe(r rune) bool {
	return r == '\'' || r == '\u2018' || r == '\u2019'
}
