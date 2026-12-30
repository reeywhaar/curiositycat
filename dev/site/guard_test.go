package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// custom is how the site of the tests wants its visitors challenged.
func custom(r *http.Request) map[string]string {
	return map[string]string{"Difficulty": "17", "Text": "Ça arrive, à 100 %…"}
}

// through sends r past a guard whose curiositycat is verdict, to a site that echoes the body.
func through(t *testing.T, verdict http.HandlerFunc, r *http.Request) *http.Response {
	t.Helper()
	cat := httptest.NewServer(verdict)
	defer cat.Close()
	w := httptest.NewRecorder()
	guard(cat.URL, custom, slog.New(slog.DiscardHandler), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "site: ")
		io.Copy(w, r.Body)
	})).ServeHTTP(w, r)
	return w.Result()
}

func body(resp *http.Response) string {
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func TestAPassReachesTheSiteWithItsBody(t *testing.T) {
	r := httptest.NewRequest("POST", "http://example.com/form?a=1", strings.NewReader("word=hello"))
	r.RemoteAddr = "172.18.0.2:41000"
	r.Header.Set("X-Forwarded-For", "203.0.113.7")
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("Cookie", "a=1")
	r.Header.Set("User-Agent", "Mozilla/5.0")
	r.Header.Set("X-Curiositycat-Challenge", "1.2.3:4")
	// A visitor's own idea of how to be challenged stays here.
	r.Header.Set("X-Curiositycat-Difficulty", "1")
	r.Header.Set("X-Curiositycat-Lang", "xx")
	resp := through(t, func(w http.ResponseWriter, r *http.Request) {
		for k, want := range map[string]string{
			"X-Forwarded-Uri": "/form?a=1", "X-Forwarded-Host": "example.com", "X-Forwarded-Proto": "https",
			"X-Forwarded-For": "203.0.113.7, 172.18.0.2", "Cookie": "a=1", "User-Agent": "Mozilla/5.0",
			"X-Curiositycat-Challenge": "1.2.3:4", "X-Curiositycat-Difficulty": "17", "X-Curiositycat-Lang": "",
			"X-Curiositycat-Text": url.PathEscape("Ça arrive, à 100 %…"),
		} {
			if got := r.Header.Get(k); got != want {
				t.Errorf("%s = %q, want %q", k, got, want)
			}
		}
		w.Header().Set("Curiositycat-Verdict", "pass")
		w.WriteHeader(http.StatusNoContent)
	}, r)
	if got := body(resp); got != "site: word=hello" {
		t.Errorf("the site answered %q", got)
	}
}

func TestAChallengeAndAPassAreRelayed(t *testing.T) {
	resp := through(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Curiositycat-Verdict", "challenge")
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, "the page")
	}, httptest.NewRequest("GET", "/", nil))
	if got := body(resp); resp.StatusCode != http.StatusForbidden || got != "the page" {
		t.Errorf("challenge: %d %q", resp.StatusCode, got)
	}

	resp = through(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Curiositycat-Verdict", "solved")
		w.Header().Set("Set-Cookie", "pass=1")
		w.WriteHeader(http.StatusOK)
	}, httptest.NewRequest("GET", "/", nil))
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Set-Cookie") != "pass=1" || body(resp) != "" {
		t.Errorf("solved: %d %v", resp.StatusCode, resp.Header)
	}
}

func TestWithoutAVerdictTheSiteIsOpen(t *testing.T) {
	resp := through(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "broken", http.StatusInternalServerError)
	}, httptest.NewRequest("GET", "/", nil))
	if got := body(resp); got != "site: " {
		t.Errorf("a broken curiositycat: %q", got)
	}

	w := httptest.NewRecorder()
	guard("http://127.0.0.1:1", nil, slog.New(slog.DiscardHandler), pages(nil)).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != http.StatusOK {
		t.Errorf("an absent curiositycat: %d", w.Code)
	}
}
