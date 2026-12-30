// Command site is the service behind curiositycat in the dev run: a few pages, a form, and a way
// to throw the pass away and be challenged again.
package main

import (
	"cmp"
	_ "embed"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	// The same for every visitor here. A site in more than one language would look at the request.
	challenge := map[string]string{
		"Difficulty":    os.Getenv("CHALLENGE_DIFFICULTY"),
		"Text":          os.Getenv("CHALLENGE_TEXT"),
		"Cookie":        cmp.Or(os.Getenv("CHALLENGE_COOKIE"), "curiositycat"),
		"Cookie-Domain": os.Getenv("CHALLENGE_COOKIE_DOMAIN"),
	}
	custom := func(*http.Request) map[string]string { return challenge }
	srv := guard(os.Getenv("CHECK_URL"), custom, log, pages(challenge))
	if err := http.ListenAndServe(":80", srv); err != nil {
		log.Error("stopped", "error", err)
		os.Exit(1)
	}
}

//go:embed page.html
var pageHTML string

var page = template.Must(template.New("page").Parse(pageHTML))

type view struct {
	Title string

	Home                                   bool
	Until, Cookie, Domain, Difficulty, URL string

	Says, What, Back string
}

func pages(challenge map[string]string) http.Handler {
	show := func(w http.ResponseWriter, v view) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page.Execute(w, v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		show(w, view{
			Title: "You’re in", Home: true, Back: "/", URL: "http://" + r.Host + "/",
			Until:  until(r, challenge["Cookie"]),
			Cookie: challenge["Cookie"], Domain: challenge["Cookie-Domain"], Difficulty: challenge["Difficulty"],
		})
	})
	mux.HandleFunc("GET /page/{n}", func(w http.ResponseWriter, r *http.Request) {
		show(w, view{Title: "Page " + r.PathValue("n"), Says: "Asked for as", What: r.URL.RequestURI(), Back: r.URL.RequestURI()})
	})
	mux.HandleFunc("POST /form", func(w http.ResponseWriter, r *http.Request) {
		show(w, view{Title: "The form arrived", Says: "It said", What: r.FormValue("word"), Back: "/"})
	})
	mux.HandleFunc("POST /forget", func(w http.ResponseWriter, r *http.Request) {
		// The cookie of the domain and the one of this host, whichever it was.
		for _, domain := range []string{"", challenge["Cookie-Domain"]} {
			http.SetCookie(w, &http.Cookie{Name: challenge["Cookie"], Domain: domain, Path: "/", MaxAge: -1})
		}
		back := r.URL.Query().Get("to")
		if !strings.HasPrefix(back, "/page/") {
			back = "/"
		}
		http.Redirect(w, r, back, http.StatusSeeOther)
	})
	return mux
}

// until reads when the newest pass runs out, which is the first thing in the cookie. Only to show
// it: whether the pass is any good is for curiositycat to say.
func until(r *http.Request, cookie string) string {
	c, err := r.Cookie(cookie)
	if err != nil {
		return ""
	}
	expiry, _, _ := strings.Cut(c.Value, ".")
	at, err := strconv.ParseInt(expiry, 10, 64)
	if err != nil {
		return ""
	}
	return time.Unix(at, 0).UTC().Format("2 January 2006")
}
