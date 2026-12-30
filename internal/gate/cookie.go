package gate

import (
	"net"
	"net/http"
	"strings"
)

const (
	usualCookie   = "curiositycat"
	passSeparator = "_"

	// keptPasses is how many networks one browser has a pass for at once: at home and on mobile
	// data, over IPv4 and over IPv6. With room for one, every move between them would replace the
	// pass that the next move needs.
	keptPasses = 4
)

// cookie is where a visitor's passes are kept, as the service wants it.
type cookie struct {
	name string
	// domain is empty for a cookie of one host.
	domain string
}

// site is what a pass is made for: the domain, when the cookie is shared by all of it, or the
// passes in that cookie would be good on none of its other hosts.
//
// A host outside the domain gets a cookie of its own. The browser would refuse the shared one, and
// refusing here instead would open the site to anybody who sends it a strange Host.
func (c cookie) site(host string) string {
	name := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		name = h
	}
	if c.domain != "" && (name == c.domain || strings.HasSuffix(name, "."+c.domain)) {
		return c.domain
	}
	return host
}

// passes are what the visitor brought. There may be two cookies of the name, one of the host and
// one of the domain, and anything at all in them, so no more is read than two could hold.
func (c cookie) passes(r *http.Request) []string {
	var out []string
	for _, each := range r.CookiesNamed(c.name) {
		for pass := range strings.SplitSeq(each.Value, passSeparator) {
			if len(out) == 2*keptPasses {
				return out
			}
			out = append(out, pass)
		}
	}
	return out
}
