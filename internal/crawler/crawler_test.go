package crawler

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"
)

const googlebot = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"

type fakeDNS struct {
	names map[string][]string
	addrs map[string]string
	err   error
	asked int
}

func (f *fakeDNS) LookupAddr(_ context.Context, addr string) ([]string, error) {
	f.asked++
	if f.err != nil {
		return nil, f.err
	}
	if n, ok := f.names[addr]; ok {
		return n, nil
	}
	return nil, &net.DNSError{IsNotFound: true}
}

func (f *fakeDNS) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if a, ok := f.addrs[host]; ok {
		return []netip.Addr{netip.MustParseAddr(a)}, nil
	}
	return nil, &net.DNSError{IsNotFound: true}
}

func TestVerified(t *testing.T) {
	dns := &fakeDNS{
		names: map[string][]string{
			"66.249.66.1":  {"crawl-66-249-66-1.googlebot.com."},
			"203.0.113.1":  {"crawl-203-0-113-1.googlebot.com."},
			"203.0.113.2":  {"googlebot.com.evil.example."},
			"203.0.113.3":  {"evilgooglebot.com."},
			"40.77.167.1":  {"msnbot-40-77-167-1.search.msn.com."},
			"2001:db8::66": {"crawl-v6.googlebot.com."},
		},
		addrs: map[string]string{
			"crawl-66-249-66-1.googlebot.com.": "66.249.66.1",
			// Named by whoever owns 203.0.113.1, and leading back to Google.
			"crawl-203-0-113-1.googlebot.com.":   "66.249.66.1",
			"googlebot.com.evil.example.":        "203.0.113.2",
			"evilgooglebot.com.":                 "203.0.113.3",
			"msnbot-40-77-167-1.search.msn.com.": "40.77.167.1",
			"crawl-v6.googlebot.com.":            "2001:db8::66",
		},
	}
	v := New(dns, time.Now)
	for _, c := range []struct {
		name, ua, addr string
		want           bool
	}{
		{"Googlebot", googlebot, "66.249.66.1", true},
		{"Googlebot over IPv6", googlebot, "2001:db8::66", true},
		{"bingbot", "Mozilla/5.0 (compatible; bingbot/2.0)", "40.77.167.1", true},
		{"a borrowed name that does not lead back", googlebot, "203.0.113.1", false},
		{"a domain that only contains Google's", googlebot, "203.0.113.2", false},
		{"a domain that only ends like Google's", googlebot, "203.0.113.3", false},
		{"an address with no name", googlebot, "203.0.113.4", false},
		{"bingbot from Google", "Mozilla/5.0 (compatible; bingbot/2.0)", "66.249.66.1", false},
	} {
		if named, got := v.Check(t.Context(), c.ua, netip.MustParseAddr(c.addr)); !named || got != c.want {
			t.Errorf("%s: named %v, verified %v", c.name, named, got)
		}
	}
}

func TestABrowserCostsNoLookup(t *testing.T) {
	dns := &fakeDNS{}
	named, verified := New(dns, time.Now).Check(t.Context(), "Mozilla/5.0 Firefox/140.0", netip.MustParseAddr("203.0.113.1"))
	if named || verified || dns.asked != 0 {
		t.Error("a browser was looked up")
	}
}

func TestAnAnswerIsKept(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	addr := netip.MustParseAddr("203.0.113.1")
	dns := &fakeDNS{}
	v := New(dns, func() time.Time { return at })
	ask := func() { v.Check(t.Context(), googlebot, addr) }

	ask()
	ask()
	if dns.asked != 1 {
		t.Errorf("asked %d times, want 1", dns.asked)
	}
	at = at.Add(keepRefused)
	dns.err = errors.New("timeout")
	ask()
	at = at.Add(keepFailed)
	ask()
	if dns.asked != 3 {
		t.Errorf("asked %d times, want a failure kept only for %s", dns.asked, keepFailed)
	}
}
