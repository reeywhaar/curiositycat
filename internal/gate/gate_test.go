package gate

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"curiositycat/internal/config"
	"curiositycat/internal/proof"
)

const (
	firefox    = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"
	googlebot  = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"
	difficulty = 6
)

// fromGoogle verifies the one address.
type fromGoogle struct{}

func (fromGoogle) Check(_ context.Context, ua string, addr netip.Addr) (named, verified bool) {
	named = strings.Contains(ua, "Google")
	return named, named && addr.String() == "66.249.66.1"
}

type site struct {
	t   *testing.T
	h   http.Handler
	log bytes.Buffer
}

func newSite(t *testing.T) *site {
	s := &site{t: t}
	proxies, err := config.ParseProxies("private")
	if err != nil {
		t.Fatal(err)
	}
	s.h = New(Options{
		Keeper:         proof.NewKeeper([]byte("a key of the tests"), 720*time.Hour, time.Now),
		Difficulty:     difficulty,
		Crawlers:       fromGoogle{},
		TrustedProxies: proxies,
		Log:            slog.New(slog.NewJSONHandler(&s.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	return s
}

// ask is what a service sends about a visitor asking for uri, with headers over the usual ones.
func (s *site) ask(uri string, headers ...string) *http.Response {
	s.t.Helper()
	r := httptest.NewRequest("POST", "/check", nil)
	r.RemoteAddr = "172.18.0.5:41000"
	r.Header.Set("User-Agent", firefox)
	r.Header.Set("X-Forwarded-For", "203.0.113.7")
	r.Header.Set("X-Forwarded-Host", "example.com")
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("X-Forwarded-Uri", uri)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	return w.Result()
}

var challengeIn = regexp.MustCompile(`data-challenge="([0-9a-f.]+)"`)

func challengeOf(t *testing.T, resp *http.Response) string {
	t.Helper()
	var body bytes.Buffer
	body.ReadFrom(resp.Body)
	m := challengeIn.FindStringSubmatch(body.String())
	if m == nil {
		t.Fatalf("no challenge in a %d: %s", resp.StatusCode, body.String())
	}
	return m[1]
}

// answerTo is the header a page brings back.
func answerTo(challenge string) string {
	var nonces []string
	for n := 0; len(nonces) < proof.Solutions; n++ {
		if nonce := strconv.Itoa(n); proof.Zeroes(challenge, nonce) >= difficulty {
			nonces = append(nonces, nonce)
		}
	}
	return challenge + ":" + strings.Join(nonces, ",")
}

func want(t *testing.T, resp *http.Response, status int, verdict string) {
	t.Helper()
	if resp.StatusCode != status || resp.Header.Get(VerdictHeader) != verdict {
		t.Errorf("got %d %q, want %d %q", resp.StatusCode, resp.Header.Get(VerdictHeader), status, verdict)
	}
}

func TestAVisitorSolvesOnceAndIsLetIn(t *testing.T) {
	s := newSite(t)

	first := s.ask("/articles?page=2")
	want(t, first, http.StatusForbidden, "challenge")
	if cc := first.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("the page may be cached: %q", cc)
	}

	solved := s.ask("/articles?page=2", AnswerHeader, answerTo(challengeOf(t, first)))
	want(t, solved, http.StatusOK, "solved")
	if !regexp.MustCompile(`"msg":"solved".*"tookMs":[0-9]+}`).MatchString(s.log.String()) {
		t.Errorf("how long it took is not logged: %s", s.log.String())
	}
	if cc := solved.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("the pass may be cached: %q", cc)
	}
	cookies := solved.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("%d cookies set", len(cookies))
	}
	c := cookies[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 30*24*3600 {
		t.Errorf("cookie: %s", c.String())
	}

	pass := c.Name + "=" + c.Value
	want(t, s.ask("/", "Cookie", "theme=dark; "+pass), http.StatusNoContent, "pass")

	want(t, s.ask("/", "Cookie", pass, "X-Forwarded-For", "203.0.113.8"), http.StatusForbidden, "challenge")
	want(t, s.ask("/", "Cookie", pass, "User-Agent", firefox+" "), http.StatusForbidden, "challenge")
	want(t, s.ask("/", "Cookie", pass, "X-Forwarded-Host", "example.org"), http.StatusForbidden, "challenge")
}

func TestAWrongAnswerIsChallengedAgain(t *testing.T) {
	s := newSite(t)
	right := answerTo(challengeOf(t, s.ask("/")))
	for name, headers := range map[string][]string{
		"nonsense":                     {AnswerHeader, "nonsense"},
		"no nonce":                     {AnswerHeader, right[:strings.Index(right, ":")]},
		"a lowered difficulty":         {AnswerHeader, strings.Replace(right, "."+strconv.Itoa(difficulty)+".", ".1.", 1)},
		"somebody else's right answer": {AnswerHeader, right, "X-Forwarded-For", "203.0.113.8"},
	} {
		resp := s.ask("/", headers...)
		want(t, resp, http.StatusForbidden, "challenge")
		if len(resp.Cookies()) != 0 {
			t.Errorf("%s earned a cookie", name)
		}
		challengeOf(t, resp)
	}
}

func TestWhoIsChallenged(t *testing.T) {
	s := newSite(t)
	for _, c := range []struct {
		name, uri string
		headers   []string
		challenge bool
	}{
		{"a browser", "/", nil, true},
		{"a crawler that says so", "/", []string{"User-Agent", "Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; GPTBot/1.1; +https://openai.com/gptbot)"}, false},
		{"one that says so by its address alone", "/", []string{"User-Agent", "Mozilla/5.0 (compatible; Fetcher/1.0; +https://example.com/about)"}, false},
		{"a link preview", "/", []string{"User-Agent", "Mozilla/5.0 (compatible; Discordbot/2.0; +https://discordapp.com)"}, false},
		{"Bluesky's link preview", "/", []string{"User-Agent", "Mozilla/5.0 (compatible; Bluesky Cardyb/1.1; +mailto:support@bsky.app)"}, false},
		{"Teams' link preview", "/", []string{"User-Agent", "Mozilla/5.0 (Windows NT 6.1; WOW64) SkypeUriPreview Preview/0.5 skype-url-preview@microsoft.com"}, false},
		{"the same without its address", "/", []string{"User-Agent", "Mozilla/5.0 (Windows NT 6.1; WOW64) SkypeUriPreview Preview/0.5"}, false},
		{"one that only gives an e-mail address", "/", []string{"User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Chrome/140.0.0.0 Safari/537.36 research@example.com"}, false},
		{"one that only gives its name", "/", []string{"User-Agent", "Mozilla/5.0 (compatible; Fetcher/1.0)"}, false},
		{"a browser with nobody at it", "/", []string{"User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/140.0.0.0 Safari/537.36"}, true},
		{"an old browser's compatible", "/", []string{"User-Agent", "Mozilla/5.0 (compatible; MSIE 10.0; Windows NT 6.2)"}, true},
		{"a browser with an @ that is no address", "/", []string{"User-Agent", "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/111.0.0.0 Mobile Safari/537.36 (Ecosia android@111.0.5563.116)"}, true},
		{"nobody in particular", "/", []string{"User-Agent", ""}, true},
		{"a feed reader", "/feed.xml", []string{"User-Agent", "Feedbin feed-id:1"}, false},
		{"Googlebot", "/", []string{"User-Agent", googlebot, "X-Forwarded-For", "66.249.66.1"}, false},
		{"Googlebot from elsewhere", "/", []string{"User-Agent", googlebot}, true},
		{"robots.txt", "/robots.txt", nil, false},
		{"a well-known file", "/.well-known/security.txt", nil, false},
		{"a page by way of a well-known one", "/.well-known/../page", nil, true},
		{"the same, escaped", "/.well-known/%2e%2e/page", nil, true},
		{"a path that does not parse", "/%zz", nil, true},
	} {
		resp := s.ask(c.uri, c.headers...)
		if challenged := resp.Header.Get(VerdictHeader) == "challenge"; challenged != c.challenge {
			t.Errorf("%s: %d %s", c.name, resp.StatusCode, resp.Header.Get(VerdictHeader))
		}
	}
}

func TestTheVisitorIsNotWhoeverItSaysItIs(t *testing.T) {
	g := &gate{Options{TrustedProxies: func() config.Proxies { p, _ := config.ParseProxies("private"); return p }()}}
	for _, c := range []struct{ name, peer, xff, want string }{
		{"behind a service", "172.18.0.5:1", "203.0.113.7", "203.0.113.7"},
		{"behind a service behind a proxy", "172.18.0.5:1", "203.0.113.7, 172.18.0.2", "203.0.113.7"},
		{"naming somebody else", "172.18.0.5:1", "198.51.100.1, 203.0.113.7", "203.0.113.7"},
		{"asking directly", "203.0.113.7:1", "198.51.100.1", "203.0.113.7"},
		{"with nothing forwarded", "172.18.0.5:1", "", "172.18.0.5"},
		{"with nonsense forwarded", "172.18.0.5:1", "unknown", "172.18.0.5"},
		{"over IPv6", "172.18.0.5:1", "2001:db8::1", "2001:db8::1"},
	} {
		r := httptest.NewRequest("POST", "/check", nil)
		r.RemoteAddr = c.peer
		r.Header.Set("X-Forwarded-For", c.xff)
		if got := g.clientAddr(r).String(); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestAServiceThatForgetsTheURIIsTold(t *testing.T) {
	if resp := newSite(t).ask(""); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("got %d", resp.StatusCode)
	}
}

func TestACheckIsAPost(t *testing.T) {
	w := httptest.NewRecorder()
	newSite(t).h.ServeHTTP(w, httptest.NewRequest("GET", "/check", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("a GET got %d", w.Code)
	}
}

func TestAServiceThatAsksWronglyIsLogged(t *testing.T) {
	for name, headers := range map[string][]string{
		"X-Forwarded-Uri": {"X-Forwarded-Uri", ""},
		DifficultyHeader:  {DifficultyHeader, "hard"},
	} {
		s := newSite(t)
		want(t, s.ask("/", headers...), http.StatusBadRequest, "")
		line := s.log.String()
		for _, part := range []string{`"level":"WARN","msg":"bad request"`, name, `"service":"172.18.0.5:41000"`, `"host":"example.com"`} {
			if !strings.Contains(line, part) {
				t.Errorf("%s: no %s in %q", name, part, line)
			}
		}
	}
}

func TestAQueryIsNotLogged(t *testing.T) {
	s := newSite(t)
	s.ask("/reset?token=hunter2")
	s.ask("/reset?token=hunter2", "User-Agent", "curl/8")
	if s.log.Len() == 0 || strings.Contains(s.log.String(), "hunter2") {
		t.Errorf("log: %s", s.log.String())
	}
}
