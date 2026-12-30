package gate

import (
	_ "embed"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"curiositycat/internal/proof"
)

// The page is one file with everything in it: until it is solved, whatever else it asked the
// site for would be answered with the page.
//
//go:embed page.html
var page string

// DifficultyHeader is how hard a challenge the service wants for this visitor.
const DifficultyHeader = "X-Curiositycat-Difficulty"

// The cookie a service wants the passes in, instead of one named curiositycat for its host alone.
const (
	CookieHeader       = "X-Curiositycat-Cookie"
	CookieDomainHeader = "X-Curiositycat-Cookie-Domain"
)

// texts are what the page says, and the headers a service puts it in its own words with.
var texts = []struct{ header, placeholder, usual string }{
	{"X-Curiositycat-Lang", "{{lang}}", "en"},
	{"X-Curiositycat-Text", "{{text}}", "Wait a bit..."},
	{"X-Curiositycat-Text-Cookies", "{{cookies}}", "Allow cookies for this site, then reload the page."},
	{"X-Curiositycat-Text-Error", "{{error}}", "Something went wrong. Reload the page to try again."},
	{"X-Curiositycat-Text-Noscript", "{{noscript}}", "This page needs JavaScript to open."},
}

// how is the way one visitor is challenged.
type how struct {
	difficulty int
	cookie     cookie
	// texts are escaped, and in pairs of a placeholder and what replaces it.
	texts []string
}

// howOf reads what the service asked for, and is wrong rather than quiet about what it cannot read.
func (g *gate) howOf(r *http.Request) (how, error) {
	h := how{difficulty: g.Difficulty, cookie: cookie{name: usualCookie}}
	if raw := r.Header.Get(DifficultyHeader); raw != "" {
		n, err := proof.ParseDifficulty(raw)
		if err != nil {
			return how{}, fmt.Errorf("%s: %w", DifficultyHeader, err)
		}
		h.difficulty = n
	}

	name, err := decoded(r, CookieHeader)
	if err != nil {
		return how{}, err
	}
	if name != "" {
		if err := (&http.Cookie{Name: name}).Valid(); err != nil {
			return how{}, fmt.Errorf("%s: %q cannot be a cookie's name", CookieHeader, name)
		}
		h.cookie.name = name
	}
	domain, err := decoded(r, CookieDomainHeader)
	if err != nil {
		return how{}, err
	}
	h.cookie.domain = strings.ToLower(strings.TrimPrefix(domain, "."))

	for _, t := range texts {
		text, err := decoded(r, t.header)
		if err != nil {
			return how{}, err
		}
		if text == "" {
			text = t.usual
		}
		h.texts = append(h.texts, t.placeholder, html.EscapeString(text))
	}
	return h, nil
}

// decoded is a header's value, or nothing. It is percent-encoded UTF-8, since many HTTP clients
// refuse or mangle anything but ASCII in a header.
func decoded(r *http.Request, header string) (string, error) {
	raw := r.Header.Get(header)
	value, err := url.PathUnescape(raw)
	if err != nil || !utf8.ValidString(value) {
		return "", fmt.Errorf("%s: %q is not percent-encoded UTF-8", header, raw)
	}
	return value, nil
}

// writePage puts the challenge in unescaped: it is digits, dots and hex.
func (h how) writePage(w io.Writer, challenge string) {
	strings.NewReplacer(append(h.texts, "{{challenge}}", challenge)...).WriteString(w, page)
}
