// Package crawler tells a search engine's crawler from something using its name.
//
// The user agent is anybody's to write, and Googlebot's is a favourite. What cannot be written is
// the reverse DNS of the address, which belongs to whoever owns it. Google, Bing, Yandex and
// Apple all document the same check: the address's name is under one of their domains, and that
// name leads back to the address. The second half matters, since the owner of an address can name
// it anything.
package crawler

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// engines are the search engines let through: what their crawlers' user agents contain, and the
// domains their addresses are named under. googleusercontent.com is left out, though Google lists
// it for fetches its users ask for: it also names every rented Google Cloud machine.
var engines = []struct {
	mark    string
	domains []string
}{
	{"Google", []string{".googlebot.com.", ".google.com."}},
	{"bingbot", []string{".search.msn.com."}},
	{"yandex.com/bots", []string{".yandex.ru.", ".yandex.net.", ".yandex.com."}},
	{"Applebot", []string{".applebot.apple.com."}},
}

const (
	// lookupTimeout is as long as a request waits on DNS, the first time an address is seen.
	lookupTimeout = 2 * time.Second

	keepVerified = 24 * time.Hour
	keepRefused  = time.Hour
	// keepFailed is short: DNS that did not answer says nothing about the address.
	keepFailed = time.Minute

	// maxKept bounds the memory somebody could make this use by asking from many addresses.
	maxKept = 10_000
)

// Resolver is the part of net.Resolver this needs.
type Resolver interface {
	LookupAddr(ctx context.Context, addr string) ([]string, error)
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

type answer struct {
	verified bool
	until    time.Time
}

// Verifier checks crawlers, and remembers what it found.
type Verifier struct {
	resolver Resolver
	now      func() time.Time

	mu   sync.Mutex
	kept map[key]answer
}

type key struct {
	mark string
	addr netip.Addr
}

// New is a Verifier asking resolver.
func New(resolver Resolver, now func() time.Time) *Verifier {
	return &Verifier{resolver: resolver, now: now, kept: map[key]answer{}}
}

// Check reports whether a user agent names a search engine, and whether addr is that engine's. One
// that names none costs no lookup.
func (v *Verifier) Check(ctx context.Context, userAgent string, addr netip.Addr) (named, verified bool) {
	for _, e := range engines {
		if strings.Contains(userAgent, e.mark) {
			return true, v.check(ctx, key{e.mark, addr}, e.domains)
		}
	}
	return false, false
}

func (v *Verifier) check(ctx context.Context, k key, domains []string) bool {
	v.mu.Lock()
	a, ok := v.kept[k]
	v.mu.Unlock()
	if ok && v.now().Before(a.until) {
		return a.verified
	}

	verified, err := v.lookup(ctx, k.addr, domains)
	keep := keepRefused
	switch {
	case verified:
		keep = keepVerified
	case err != nil:
		keep = keepFailed
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.kept) >= maxKept {
		clear(v.kept)
	}
	v.kept[k] = answer{verified, v.now().Add(keep)}
	return verified
}

// lookup returns an error only when DNS did not answer. An address with no name is an answer.
func (v *Verifier) lookup(ctx context.Context, addr netip.Addr, domains []string) (bool, error) {
	// Not the request's own cancellation: a visitor that hangs up would leave a wrong answer
	// behind for the next one.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lookupTimeout)
	defer cancel()

	names, err := v.resolver.LookupAddr(ctx, addr.String())
	if err != nil {
		return false, unanswered(err)
	}
	for _, name := range names {
		if !under(name, domains) {
			continue
		}
		addrs, err := v.resolver.LookupNetIP(ctx, "ip", name)
		if err != nil {
			return false, unanswered(err)
		}
		for _, a := range addrs {
			if a.Unmap() == addr {
				return true, nil
			}
		}
	}
	return false, nil
}

func under(name string, domains []string) bool {
	name = strings.ToLower(name)
	for _, d := range domains {
		if strings.HasSuffix(name, d) {
			return true
		}
	}
	return false
}

func unanswered(err error) error {
	var dns *net.DNSError
	if errors.As(err, &dns) && dns.IsNotFound {
		return nil
	}
	return err
}
