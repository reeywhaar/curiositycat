package proof

import (
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

const firefox = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"

var visitor = Visitor{Site: "example.com", Addr: netip.MustParseAddr("203.0.113.7"), UserAgent: firefox}

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func keeper() (*Keeper, *clock) {
	c := &clock{time.Unix(1_800_000_000, 0)}
	return NewKeeper([]byte("a key of the tests, long enough"), 720*time.Hour, c.now), c
}

func solve(t *testing.T, challenge string, difficulty int) string {
	t.Helper()
	var nonces []string
	for n := range 1 << 20 {
		if nonce := strconv.Itoa(n); Zeroes(challenge, nonce) >= difficulty {
			if nonces = append(nonces, nonce); len(nonces) == Solutions {
				return strings.Join(nonces, ",")
			}
		}
	}
	t.Fatal("not solved in a million tries")
	return ""
}

func otherVisitors() map[string]Visitor {
	host, addr, ua := visitor, visitor, visitor
	host.Site = "example.org"
	addr.Addr = netip.MustParseAddr("203.0.113.8")
	ua.UserAgent = "Mozilla/5.0 Chrome/140"
	return map[string]Visitor{"another site": host, "another address": addr, "another browser": ua}
}

func TestASolvedChallengeIsAccepted(t *testing.T) {
	k, clk := keeper()
	clk.at = clk.at.Add(345 * time.Millisecond)
	c := k.Challenge(visitor, 8)
	clk.at = clk.at.Add(6667 * time.Millisecond)
	took, err := k.Solve(visitor, c, solve(t, c, 8))
	if err != nil {
		t.Errorf("a solution was refused: %v", err)
	}
	if took != 6667*time.Millisecond {
		t.Errorf("it took %s, want 6.667s", took)
	}
}

func TestAnAnswerIsRefused(t *testing.T) {
	k, clk := keeper()
	c := k.Challenge(visitor, 8)
	nonce := solve(t, c, 8)

	for name, v := range otherVisitors() {
		if _, err := k.Solve(v, c, nonce); !errors.Is(err, ErrForged) {
			t.Errorf("from %s: %v", name, err)
		}
	}

	wrong := 0
	for Zeroes(c, strconv.Itoa(wrong)) >= 8 {
		wrong++
	}
	first, others, _ := strings.Cut(nonce, ",")
	for name, nonces := range map[string]string{
		"nothing":              "",
		"one nonce":            first,
		"one nonce, repeated":  strings.Repeat(first+",", Solutions-1) + first,
		"one missing":          others,
		"one with few zeroes":  strconv.Itoa(wrong) + "," + others,
		"one more than wanted": nonce + "," + first,
		"far too much":         strings.Repeat("0,", 1<<20),
	} {
		if _, err := k.Solve(visitor, c, nonces); !errors.Is(err, ErrUnsolved) {
			t.Errorf("with %s: %v", name, err)
		}
	}

	// The difficulty is in the challenge, where the visitor could write an easier one.
	easier := strings.Replace(c, ".8.", ".1.", 1)
	if _, err := k.Solve(visitor, easier, solve(t, easier, 1)); !errors.Is(err, ErrForged) {
		t.Errorf("with the difficulty lowered: %v", err)
	}

	for _, junk := range []string{"", ".", "..", "...", "1.1.1", c + "0"} {
		if _, err := k.Solve(visitor, junk, nonce); !errors.Is(err, ErrForged) {
			t.Errorf("challenge %q: %v", junk, err)
		}
	}

	clk.at = clk.at.Add(challengeTTL)
	if _, err := k.Solve(visitor, c, nonce); !errors.Is(err, ErrExpired) {
		t.Errorf("too late: %v", err)
	}
}

func TestAPassIsForOneVisitorAndForATime(t *testing.T) {
	k, clk := keeper()
	pass := k.Pass(visitor)
	if !k.Passes(visitor, pass) {
		t.Fatal("a fresh pass was refused")
	}
	for name, v := range otherVisitors() {
		if k.Passes(v, pass) {
			t.Errorf("the pass works from %s", name)
		}
	}
	for _, junk := range []string{"", ".", "9999999999.", pass + "0", "9" + pass} {
		if k.Passes(visitor, junk) {
			t.Errorf("%q passes", junk)
		}
	}
	other := NewKeeper([]byte("another key, also long enough"), time.Hour, clk.now)
	if other.Passes(visitor, pass) {
		t.Error("the pass works under another key")
	}

	clk.at = clk.at.Add(720*time.Hour - time.Second)
	if !k.Passes(visitor, pass) {
		t.Error("the pass ended early")
	}
	clk.at = clk.at.Add(time.Second)
	if k.Passes(visitor, pass) {
		t.Error("the pass outlived its time")
	}
}

func TestLasting(t *testing.T) {
	k, clk := keeper()
	pass := k.Pass(visitor)
	if !k.Lasting(pass) {
		t.Error("a fresh pass does not last")
	}
	for _, junk := range []string{"", "x", pass + "0", pass + "; Domain=evil.example", "9999999999.zz"} {
		if k.Lasting(junk) {
			t.Errorf("%q is taken for a pass", junk)
		}
	}
	clk.at = clk.at.Add(720 * time.Hour)
	if k.Lasting(pass) {
		t.Error("a pass that ran out lasts")
	}
}

// A challenge costs nothing to get, so it must not do as a pass.
func TestAChallengeIsNotAPass(t *testing.T) {
	k, _ := keeper()
	expiry, rest, _ := strings.Cut(k.Challenge(visitor, 8), ".")
	_, signature, _ := strings.Cut(rest, ".")
	if k.Passes(visitor, expiry+"."+signature) {
		t.Error("a challenge's signature passes")
	}
}

func TestAnIPv6VisitorIsItsNetwork(t *testing.T) {
	k, _ := keeper()
	at := func(s string) Visitor { v := visitor; v.Addr = netip.MustParseAddr(s); return v }
	pass := k.Pass(at("2001:db8:1:2:aaaa::1"))
	if !k.Passes(at("2001:db8:1:2:bbbb::2"), pass) {
		t.Error("a new address in the same /64 lost the pass")
	}
	if k.Passes(at("2001:db8:1:3:aaaa::1"), pass) {
		t.Error("the pass works from another /64")
	}
	if !k.Passes(at("::ffff:203.0.113.7"), k.Pass(visitor)) {
		t.Error("an IPv4 address written as IPv6 is another visitor")
	}
}

// The page hashes the first 64 bytes once, and fits the rest in one block with its padding. A
// challenge outside these lengths would be hashed wrongly there, and never solved.
func TestAChallengeIsALengthThePageCanHash(t *testing.T) {
	for _, difficulty := range []int{1, MaxDifficulty} {
		k, _ := keeper()
		n := len(k.Challenge(visitor, difficulty) + ":")
		if n < 64 || n+maxNonce > 64+55 {
			t.Errorf("at difficulty %d the challenge is %d bytes", difficulty, n)
		}
	}
}
