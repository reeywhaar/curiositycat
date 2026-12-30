package gate

import (
	"net/http"
	"strings"
	"testing"
)

// pass solves a challenge the way headers say, and returns the cookie it earned.
func (s *site) pass(headers ...string) *http.Cookie {
	s.t.Helper()
	answer := answerTo(challengeOf(s.t, s.ask("/", headers...)))
	resp := s.ask("/", append(headers, AnswerHeader, answer)...)
	want(s.t, resp, http.StatusOK, "solved")
	if n := len(resp.Cookies()); n != 1 {
		s.t.Fatalf("%d cookies set", n)
	}
	return resp.Cookies()[0]
}

func TestACookieOfTheServicesOwn(t *testing.T) {
	s := newSite(t)
	if c := s.pass(); c.Name != "curiositycat" || c.Domain != "" {
		t.Errorf("the usual cookie is %s", c)
	}

	named := []string{CookieHeader, "seen"}
	c := s.pass(named...)
	if c.Name != "seen" {
		t.Errorf("the cookie is %s", c)
	}
	want(t, s.ask("/", append(named, "Cookie", "seen="+c.Value)...), http.StatusNoContent, "pass")
	want(t, s.ask("/", append(named, "Cookie", "curiositycat="+c.Value)...), http.StatusForbidden, "challenge")
}

func TestADomainSharesAPass(t *testing.T) {
	s := newSite(t)
	at := func(host, domain string, more ...string) []string {
		return append([]string{"X-Forwarded-Host", host, CookieDomainHeader, domain}, more...)
	}
	c := s.pass(at("www.example.com", "example.com")...)
	if c.Domain != "example.com" {
		t.Errorf("the cookie is %s", c)
	}
	brought := "curiositycat=" + c.Value
	for _, host := range []string{"example.com", "shop.example.com", "Shop.Example.com:8443"} {
		want(t, s.ask("/", at(host, ".Example.com", "Cookie", brought)...), http.StatusNoContent, "pass")
	}
	// The same pass where the service does not share it, and where the host only looks alike.
	want(t, s.ask("/", "X-Forwarded-Host", "shop.example.com", "Cookie", brought), http.StatusForbidden, "challenge")
	want(t, s.ask("/", at("notexample.com", "example.com", "Cookie", brought)...), http.StatusForbidden, "challenge")
}

// A visitor writes the Host, so a wrong one must not be a way in.
func TestAHostOutsideTheDomainIsChallengedForItself(t *testing.T) {
	s := newSite(t)
	headers := []string{"X-Forwarded-Host", "example.org", CookieDomainHeader, "example.com"}
	c := s.pass(headers...)
	if c.Domain != "" {
		t.Errorf("the cookie is %s", c)
	}
	want(t, s.ask("/", append(headers, "Cookie", "curiositycat="+c.Value)...), http.StatusNoContent, "pass")
	if !strings.Contains(s.log.String(), "not in the domain") {
		t.Error("nothing was said about it")
	}
}

func TestEveryNetworkOfAVisitorKeepsItsPass(t *testing.T) {
	s := newSite(t)
	networks := []string{"203.0.113.7", "2001:db8:1:2::1", "198.51.100.1", "2001:db8:3:4::1"}
	jar := "junk_" + strings.Repeat("0", 200)
	for _, ip := range networks {
		jar = s.pass("X-Forwarded-For", ip, "Cookie", "curiositycat="+jar).Value
	}
	for _, ip := range networks {
		want(t, s.ask("/", "X-Forwarded-For", ip, "Cookie", "curiositycat="+jar), http.StatusNoContent, "pass")
	}
	if strings.Contains(jar, "junk") || strings.Count(jar, passSeparator) != keptPasses-1 {
		t.Errorf("the cookie holds %q", jar)
	}

	// The fifth takes the place of the oldest.
	jar = s.pass("X-Forwarded-For", "198.51.100.9", "Cookie", "curiositycat="+jar).Value
	want(t, s.ask("/", "X-Forwarded-For", networks[1], "Cookie", "curiositycat="+jar), http.StatusNoContent, "pass")
	want(t, s.ask("/", "X-Forwarded-For", networks[0], "Cookie", "curiositycat="+jar), http.StatusForbidden, "challenge")
}
