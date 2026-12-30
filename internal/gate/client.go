package gate

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// clientAddr is the visitor's address, which a pass is bound to.
//
// X-Forwarded-For is read only from a trusted peer, right to left: each proxy appends who it
// accepted, so the first hop that is not a trusted proxy is the visitor, and everything left of it
// is whatever the visitor sent. X-Real-IP is never read, since a proxy that does not set it passes
// the visitor's along.
func (g *gate) clientAddr(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	client, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	client = client.Unmap()

	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && g.TrustedProxies.Trusts(client); i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		client = hop.Unmap()
	}
	return client
}
