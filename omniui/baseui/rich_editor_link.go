package baseui

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

func validRichLink(link string) bool {
	if link == "" {
		return true
	}
	if !utf8.ValidString(link) || strings.IndexFunc(link, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return false
	}
	u, err := url.Parse(link)
	if err != nil || u.User != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.Hostname() != ""
	case "mailto":
		return u.Opaque != ""
	}
	return false
}
