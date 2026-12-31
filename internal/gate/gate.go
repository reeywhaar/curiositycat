// Package gate is the endpoint a service asks about every request it gets, before it answers.
//
// The service sends the request's headers, and either serves the visitor itself or relays what it
// got back. That is all it has to know: the answer to a challenge comes the same way, in a header of
// one more request for the same page, so there is no address here that belongs to curiositycat.
package gate

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"strings"

	"curiositycat/internal/config"
	"curiositycat/internal/proof"
)

const (
	// VerdictHeader says what the answer is: pass, challenge or solved. It is what a
	// service goes by, and what tells a 403 from here from the site's own in an access log.
	VerdictHeader = "Curiositycat-Verdict"

	// AnswerHeader is what the page brings its solution in, as "challenge:nonce,nonce,…", asking
	// again for the address it is on.
	AnswerHeader = "X-Curiositycat-Challenge"
)

// Crawlers tells a search engine's crawler from something using its name.
type Crawlers interface {
	Check(ctx context.Context, userAgent string, addr netip.Addr) (named, verified bool)
}

// Options is what a gate is made of.
type Options struct {
	Keeper *proof.Keeper
	// Difficulty is what is asked when the service does not say.
	Difficulty     int
	Crawlers       Crawlers
	TrustedProxies config.Proxies
	Log            *slog.Logger
}

type gate struct{ Options }

// New is the whole of what curiositycat serves.
func New(o Options) http.Handler {
	g := &gate{o}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /check", g.check)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}` + "\n"))
	})
	return mux
}

func (g *gate) check(w http.ResponseWriter, r *http.Request) {
	uri := r.Header.Get("X-Forwarded-Uri")
	if uri == "" {
		// Loud, because the quiet version seems to work, and hides robots.txt behind a challenge.
		g.badRequest(w, r, "X-Forwarded-Uri is missing: it names what the visitor asked for")
		return
	}
	how, err := g.howOf(r)
	if err != nil {
		g.badRequest(w, r, err.Error())
		return
	}
	// One that does not parse is still a page somebody asked for, and none of the special ones.
	asked, err := url.ParseRequestURI(uri)
	if err != nil {
		asked = &url.URL{}
	}

	host := strings.ToLower(r.Header.Get("X-Forwarded-Host"))
	v := proof.Visitor{Site: how.cookie.site(host), Addr: g.clientAddr(r), UserAgent: r.UserAgent()}
	// The path without its query, where people put tokens.
	log := g.Log.With("ip", v.Addr.String(), "host", host, "path", asked.Path, "ua", v.UserAgent)

	if answer := r.Header.Get(AnswerHeader); answer != "" {
		challenge, nonces, _ := strings.Cut(answer, ":")
		took, err := g.Keeper.Solve(v, challenge, nonces)
		if err == nil {
			log.Info("solved", "tookMs", took.Milliseconds())
			if d := how.cookie.domain; d != "" && v.Site != d {
				log.Warn("the cookie is for this host alone, which is not in the domain asked for", "domain", d)
			}
			g.solved(w, r, v, how.cookie)
			return
		}
		// Too late, or from a network that changed meanwhile: judged as if it had not come.
		level := slog.LevelWarn
		if errors.Is(err, proof.ErrExpired) {
			level = slog.LevelInfo
		}
		log.Log(r.Context(), level, "refused", "why", err.Error())
	}

	if why := g.passes(r, v, how.cookie, asked.Path); why != "" {
		log.Debug("passed", "why", why)
		w.Header().Set(VerdictHeader, "pass")
		w.WriteHeader(http.StatusNoContent)
		return
	}

	log.Info("challenged")
	w.Header().Set(VerdictHeader, "challenge")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusForbidden)
	how.writePage(w, g.Keeper.Challenge(v, how.difficulty))
}

// badRequest answers a service that asked wrongly. It lets its visitors through meanwhile, and may keep
// the reason to itself, so it is logged here too, with the service's own address.
func (g *gate) badRequest(w http.ResponseWriter, r *http.Request, why string) {
	g.Log.Warn("bad request", "why", why, "service", r.RemoteAddr, "host", r.Header.Get("X-Forwarded-Host"))
	http.Error(w, why, http.StatusBadRequest)
}

// passes says why a request is let through, or nothing when it is not.
func (g *gate) passes(r *http.Request, v proof.Visitor, c cookie, asked string) string {
	for _, pass := range c.passes(r) {
		if g.Keeper.Passes(v, pass) {
			return "pass"
		}
	}
	// Cleaned first, or /.well-known/../page would be a way around.
	switch p := path.Clean(asked); {
	case p == "/robots.txt", strings.HasPrefix(p, "/.well-known/"):
		return "open path"
	case !claimsBrowser(v.UserAgent):
		return "not a browser"
	}
	// A search engine's name is worth stealing, since sites make way for it, so it is the one that
	// is not taken at its word.
	if named, verified := g.Crawlers.Check(r.Context(), v.UserAgent, v.Addr); verified {
		return "search engine"
	} else if !named && saysItIsABot(v.UserAgent) {
		return "says it is a bot"
	}
	return ""
}

// botMark is what no browser says of itself: that it is a bot, or somewhere to read or write about
// it. Link previews are often known by nothing else, as Teams' is by "SkypeUriPreview Preview/0.5".
var botMark = regexp.MustCompile(`(?i)bot\b|crawler|spider|preview|https?://|mailto:|\w@[\w.-]+\.[a-z]{2}`)

// saysItIsABot reports whether a crawler gives itself away within a browser's user agent, as in
// "Mozilla/5.0 (compatible; Something/1.0)". Letting it through is the point: saying so has to be
// cheaper than pretending. Internet Explorer called itself compatible too, and is still a browser.
func saysItIsABot(userAgent string) bool {
	return botMark.MatchString(userAgent) ||
		strings.Contains(userAgent, "compatible;") && !strings.Contains(userAgent, "MSIE")
}

// claimsBrowser reports whether a user agent is a browser's, or something dressed as one. Every
// browser's begins with Mozilla. Saying nothing at all is taken for a disguise too.
func claimsBrowser(userAgent string) bool {
	return userAgent == "" || strings.Contains(userAgent, "Mozilla")
}

// solved gives the visitor its pass. There is nothing to show: the page loads itself again.
func (g *gate) solved(w http.ResponseWriter, r *http.Request, v proof.Visitor, c cookie) {
	passes := []string{g.Keeper.Pass(v)}
	for _, pass := range c.passes(r) {
		if len(passes) < keptPasses && g.Keeper.Lasting(pass) {
			passes = append(passes, pass)
		}
	}
	// Set by a response and not by the page's script: Safari keeps a script's cookie for seven
	// days at most.
	set := &http.Cookie{
		Name:     c.name,
		Value:    strings.Join(passes, passSeparator),
		Path:     "/",
		MaxAge:   int(g.Keeper.PassTTL().Seconds()),
		HttpOnly: true,
		Secure:   r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
	}
	if v.Site == c.domain {
		set.Domain = c.domain
	}
	http.SetCookie(w, set)
	w.Header().Set(VerdictHeader, "solved")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}
