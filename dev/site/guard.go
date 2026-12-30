package main

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// guard asks curiositycat about every request before next sees it, and relays the challenge when
// that is the verdict. It is written to be copied into another service: checkURL is
// http://curiositycat/check there, on a Docker network the two share.
//
// custom says how to challenge a visitor, as headers of docs/check.md: "Difficulty", "Lang",
// "Text", "Text-Cookies", "Text-Error", "Text-Noscript", "Cookie", "Cookie-Domain". What is missing or empty is curiositycat's
// own, and so is everything when custom is nil.
func guard(checkURL string, custom func(*http.Request) map[string]string, log *slog.Logger, next http.Handler) http.Handler {
	client := &http.Client{
		// curiositycat may spend two seconds in DNS, on a crawler it has not seen before.
		Timeout: 3 * time.Second,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only the headers. The body stays where it is, for next.
		ask, err := http.NewRequestWithContext(r.Context(), http.MethodPost, checkURL, nil)
		if err != nil {
			log.Error("curiositycat cannot be asked", "error", err)
			next.ServeHTTP(w, r)
			return
		}
		for _, k := range []string{"Cookie", "X-Curiositycat-Challenge"} {
			ask.Header[k] = r.Header[k]
		}
		if custom != nil {
			for k, v := range custom(r) {
				ask.Header.Set("X-Curiositycat-"+k, url.PathEscape(v))
			}
		}
		// Set even when empty, or Go would send its own.
		ask.Header.Set("User-Agent", r.UserAgent())
		ask.Header.Set("X-Forwarded-Uri", r.URL.RequestURI())
		ask.Header.Set("X-Forwarded-Host", r.Host)
		ask.Header.Set("X-Forwarded-Proto", r.Header.Get("X-Forwarded-Proto"))
		// Whoever connected goes last, as a proxy would write it: the visitor, or a proxy, which
		// has written the visitor before itself.
		peer, _, _ := net.SplitHostPort(r.RemoteAddr)
		ask.Header.Set("X-Forwarded-For", strings.Join(append(r.Header.Values("X-Forwarded-For"), peer), ", "))

		resp, err := client.Do(ask)
		if err != nil {
			// Open rather than shut: a site with crawlers in it is better than no site.
			log.Error("curiositycat did not answer", "error", err)
			next.ServeHTTP(w, r)
			return
		}
		defer resp.Body.Close()

		switch resp.Header.Get("Curiositycat-Verdict") {
		case "challenge", "solved":
			for k, v := range resp.Header {
				w.Header()[k] = v
			}
			w.WriteHeader(resp.StatusCode)
			io.Copy(w, resp.Body)
		case "pass":
			next.ServeHTTP(w, r)
		default:
			// Mostly a header it could not read, and it says which.
			said, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
			log.Error("curiositycat gave no verdict", "status", resp.Status, "said", string(said))
			next.ServeHTTP(w, r)
		}
	})
}
