package gate

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"curiositycat/internal/proof"
)

// The page's SHA-256 is written by hand, and one that is wrong leaves every visitor looking at a
// spinner. So the page's own solver is run here, and its answers checked by the server's.
func TestThePageSolvesWhatTheServerAccepts(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not here to run the page's script")
	}
	_, solver, _ := strings.Cut(page, `<script id="solver" type="text/plain">`)
	solver, _, ok := strings.Cut(solver, "</script>")
	if !ok {
		t.Fatal("the page has no solver")
	}

	v := proof.Visitor{Site: "example.com", UserAgent: firefox}
	// The first nonce tried has from one digit to as many as the server takes.
	for _, c := range []struct {
		difficulty, first, step int
	}{{1, 0, 1}, {9, 0, 1}, {9, 3, 4}, {12, 99_990, 1}, {8, 1_000_000_000_000_000, 1}} {
		k := proof.NewKeeper([]byte("a key of the tests"), time.Hour, time.Now)
		challenge := k.Challenge(v, c.difficulty)
		// A solver that never finds a nonce has to fail the test rather than hang it.
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		out, err := exec.CommandContext(ctx, node, "-e", fmt.Sprintf(
			"const found = [];\nglobalThis.postMessage = (n) => { if (found.push(n) === %d) { require('fs').writeSync(1, found.join()); process.exit(); } };\n%s\nonmessage({ data: [%q, %d, %d] });",
			proof.Solutions, solver, challenge, c.first, c.step)).CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("%+v: %v\n%s", c, err, out)
		}
		nonces := string(out)
		if _, err := k.Solve(v, challenge, nonces); err != nil {
			t.Errorf("%+v: the page answered %q: %v", c, nonces, err)
		}
	}
}

func TestThePageAsksForNothing(t *testing.T) {
	if m := regexp.MustCompile(`(src=|@import|\burl\(|https?://)[^\n]*`).FindString(page); m != "" {
		t.Errorf("the page reaches outside itself: %s", m)
	}
	if !strings.Contains(page, fmt.Sprintf("nonces.push(nonce) < %d)", proof.Solutions)) {
		t.Errorf("the page does not bring %d nonces", proof.Solutions)
	}
	if !strings.Contains(page, `"`+AnswerHeader+`"`) {
		t.Errorf("the page does not answer in %s", AnswerHeader)
	}
}

func TestAServiceChallengesInItsOwnWay(t *testing.T) {
	s := newSite(t)
	page := func(headers ...string) string {
		t.Helper()
		resp := s.ask("/", headers...)
		want(t, resp, http.StatusForbidden, "challenge")
		b, _ := io.ReadAll(resp.Body)
		if strings.Contains(string(b), "{{") {
			t.Error("a placeholder was left in the page")
		}
		return string(b)
	}

	usual := page()
	for _, text := range texts {
		if !strings.Contains(usual, text.usual) {
			t.Errorf("the page does not say %q", text.usual)
		}
		if got := page(text.header, url.PathEscape("Ça arrive, à 100 %…")); !strings.Contains(got, "Ça arrive, à 100 %…") {
			t.Errorf("%s changed nothing", text.header)
		}
		if got := page(text.header, url.PathEscape(`"><script>alert(1)</script>`)); strings.Contains(got, "<script>alert") {
			t.Errorf("%s is not escaped", text.header)
		}
	}
	if got := page(DifficultyHeader, "3"); !strings.Contains(challengeIn.FindString(got), ".3.") {
		t.Errorf("the difficulty asked for is not in %s", challengeIn.FindString(got))
	}
}

func TestAServiceIsToldWhatCannotBeRead(t *testing.T) {
	s := newSite(t)
	for header, value := range map[string]string{
		DifficultyHeader:      "hard",
		"X-Curiositycat-Text": "100% sure",
		"X-Curiositycat-Lang": "%ff",
		CookieHeader:          "a%20name",
	} {
		resp := s.ask("/", header, value)
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), header) {
			t.Errorf("%s: %s: %d %s", header, value, resp.StatusCode, b)
		}
	}
}

// Each visit is how the page was reached and how many seconds after the one before, and what comes
// of it: a challenge solved, or the page giving up.
func TestThePageGivesUpOnlyWhenNoCookieIsKept(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not here to run the page's script")
	}
	script := page[strings.LastIndex(page, "<script>")+len("<script>") : strings.LastIndex(page, "</script>")]
	const harness = `
const store = new Map();
let now = 1e12;
const visit = async (type, seconds, refused) => {
  now += seconds * 1000;
  let came = "nothing";
  const status = { set textContent(why) { came = why; } };
  const body = { dataset: { challenge: "1.1.x", cookies: "gave up", error: "error" } };
  const storage = refused ? { getItem() { throw new Error("refused"); } } : {
    getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k),
  };
  class Worker { postMessage() { for (let n = 0; n < 16; n++) this.onmessage({ data: String(n) }); } terminate() {} }
  new Function("document", "sessionStorage", "performance", "Date", "navigator", "location", "Worker", "URL", "Blob", "fetch", script)(
    { body, getElementById: () => status }, storage, { getEntriesByType: () => [{ type }] }, { now: () => now },
    { hardwareConcurrency: 1 }, { href: "/", reload() { came = "solved"; } }, Worker, { createObjectURL() {} }, class {}, async () => {});
  await new Promise(setImmediate);
  return came;
};
(async () => { const out = []; for (const v of visits) out.push(await visit(...v)); console.log(out.join()); })();`
	for name, c := range map[string]struct{ visits, want string }{
		"the pass is thrown away again and again": {`["navigate",0],["navigate",1],["navigate",1],["navigate",1],["navigate",1]`, "solved,solved,solved,solved,solved"},
		"no cookie is kept":                       {`["navigate",0],["reload",1],["reload",1],["reload",1]`, "solved,solved,solved,gave up"},
		"and then the page is reloaded by hand":   {`["navigate",0],["reload",1],["reload",1],["reload",1],["reload",5]`, "solved,solved,solved,gave up,solved"},
		"it is reloaded by hand, now and then":    {`["navigate",0],["reload",60],["reload",60],["reload",60]`, "solved,solved,solved,solved"},
		"cookies are refused":                     {`["navigate",0,true]`, "gave up"},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		out, err := exec.CommandContext(ctx, node, "-e", fmt.Sprintf("const script = %q, visits = [%s];%s", script, c.visits, harness)).CombinedOutput()
		cancel()
		if got := strings.TrimSpace(string(out)); err != nil || got != c.want {
			t.Errorf("%s: %s, want %s (%v)", name, got, c.want, err)
		}
	}
}
