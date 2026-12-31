// Package proof makes and checks the two things a visitor carries: the challenge it is handed,
// and the pass it gets for solving one.
//
// Both are signed and neither is remembered. Everything needed to check one is in it and in the
// request it comes with, which is why there is no session table, no volume, and nothing for a
// crawler to fill.
package proof

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/bits"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// MaxDifficulty is as many zero bits as the page can look for: it reads the hash's first 32-bit
// word and no more. Nobody would sit through half of that.
const MaxDifficulty = 32

// ParseDifficulty reads a difficulty somebody set.
func ParseDifficulty(raw string) (int, error) {
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > MaxDifficulty {
		return 0, fmt.Errorf("%q is not a number from 1 to %d", raw, MaxDifficulty)
	}
	return n, nil
}

// Solutions is how many nonces an answer has. One would do, and would take one visitor no time and
// another five times the average. The luck of sixteen evens out: nearly everybody waits between
// half the average and twice it.
const Solutions = 16

// challengeTTL is how long a challenge may take. Long enough for a slow phone, and for a laptop
// closed halfway; one that runs out is replaced with another.
const challengeTTL = 10 * time.Minute

// maxNonce is as long as a nonce may be: the digits of the largest number the page counts to.
const maxNonce = 16

// Why an answer was refused.
var (
	ErrForged   = errors.New("the challenge was not made for this visitor")
	ErrExpired  = errors.New("the challenge has expired")
	ErrUnsolved = errors.New("there are not enough different nonces whose hash begins with enough zeroes")
)

// Visitor is who a challenge or a pass is made for. It is worth nothing to any other.
type Visitor struct {
	// Site is the host asked for, or the domain it shares its cookie with.
	Site      string
	Addr      netip.Addr
	UserAgent string
}

// network is the part of the address that is bound. An IPv6 visitor is a /64, since a browser
// changes the rest by itself, several times a day.
func (v Visitor) network() string {
	if v.Addr.Is6() && !v.Addr.Is4In6() {
		if p, err := v.Addr.Prefix(64); err == nil {
			return p.String()
		}
	}
	return v.Addr.Unmap().String()
}

// Keeper makes challenges and passes, and knows its own.
type Keeper struct {
	key     []byte
	passTTL time.Duration
	now     func() time.Time
}

// NewKeeper signs with key.
func NewKeeper(key []byte, passTTL time.Duration, now func() time.Time) *Keeper {
	return &Keeper{key: key, passTTL: passTTL, now: now}
}

// PassTTL is how long a pass lasts, for the cookie that holds it.
func (k *Keeper) PassTTL() time.Duration { return k.passTTL }

// Challenge is "expiry.difficulty.signature". The difficulty is in it, and signed, so an answer is
// held to what was asked, whatever is being asked by then. The expiry is in milliseconds, unlike a
// pass's, since it also tells how long the answer took.
func (k *Keeper) Challenge(v Visitor, difficulty int) string {
	expiry := strconv.FormatInt(k.now().Add(challengeTTL).UnixMilli(), 10)
	zeroes := strconv.Itoa(difficulty)
	return expiry + "." + zeroes + "." + k.sign(v, "challenge", expiry, zeroes)
}

// Solve checks an answer, its nonces split by commas. Without an error it earns a pass, and took is
// the time since the challenge was made.
func (k *Keeper) Solve(v Visitor, challenge, nonces string) (took time.Duration, err error) {
	expiry, rest, _ := strings.Cut(challenge, ".")
	difficulty, signature, _ := strings.Cut(rest, ".")
	if !k.signed(signature, v, "challenge", expiry, difficulty) {
		return 0, ErrForged
	}
	until, err := strconv.ParseInt(expiry, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("read the expiry of a challenge that was signed: %w", err)
	}
	left := time.UnixMilli(until).Sub(k.now())
	if left <= 0 {
		return 0, ErrExpired
	}
	want, err := strconv.Atoi(difficulty)
	if err != nil {
		return 0, fmt.Errorf("read the difficulty of a challenge that was signed: %w", err)
	}
	// Bounded before it is split, since the visitor chose its length.
	if len(nonces) > Solutions*(maxNonce+1) {
		return 0, ErrUnsolved
	}
	seen := map[string]bool{}
	for nonce := range strings.SplitSeq(nonces, ",") {
		if seen[nonce] || len(nonce) > maxNonce || Zeroes(challenge, nonce) < want {
			return 0, ErrUnsolved
		}
		seen[nonce] = true
	}
	if len(seen) != Solutions {
		return 0, ErrUnsolved
	}
	return challengeTTL - left, nil
}

// Zeroes is how many zero bits sha256("challenge:nonce") begins with, counting no further than
// MaxDifficulty.
func Zeroes(challenge, nonce string) int {
	sum := sha256.Sum256([]byte(challenge + ":" + nonce))
	return bits.LeadingZeros32(binary.BigEndian.Uint32(sum[:4]))
}

// Pass is "expiry.signature".
func (k *Keeper) Pass(v Visitor) string {
	expiry := strconv.FormatInt(k.now().Add(k.passTTL).Unix(), 10)
	return expiry + "." + k.sign(v, "pass", expiry)
}

// Passes reports whether pass is one of ours, made for v, and still good.
func (k *Keeper) Passes(v Visitor, pass string) bool {
	expiry, signature, _ := strings.Cut(pass, ".")
	return k.signed(signature, v, "pass", expiry) && !k.expired(expiry)
}

var passLike = regexp.MustCompile(`^([0-9]{1,12})\.[0-9a-f]{64}$`)

// Lasting reports whether pass looks like one of ours that has not run out. Whether it is one can
// be told only with the visitor it was made for, and that may be this one on another network.
func (k *Keeper) Lasting(pass string) bool {
	m := passLike.FindStringSubmatch(pass)
	return m != nil && !k.expired(m[1])
}

// sign puts each field's length before it, so no two sets of fields sign the same bytes: what a
// visitor puts in its user agent cannot stand in for another field.
func (k *Keeper) sign(v Visitor, fields ...string) string {
	mac := hmac.New(sha256.New, k.key)
	for _, f := range append(fields, v.Site, v.network(), v.UserAgent) {
		fmt.Fprintf(mac, "%d:%s", len(f), f)
	}
	return hex.EncodeToString(mac.Sum(nil))
}

func (k *Keeper) signed(signature string, v Visitor, fields ...string) bool {
	return hmac.Equal([]byte(signature), []byte(k.sign(v, fields...)))
}

func (k *Keeper) expired(expiry string) bool {
	at, err := strconv.ParseInt(expiry, 10, 64)
	return err != nil || k.now().Unix() >= at
}
