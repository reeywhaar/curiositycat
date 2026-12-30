# Setting it up in a service

For an agent, or a person, putting curiositycat in front of a service. Go from top to bottom. Each
step says how to tell that it worked.

Two things change: the service's compose file gets one more container, and the service gets one
middleware around its pages. The reverse proxy, the DNS and the database stay as they are.

## Before you start

Find out, in the service's code:

1. **Which routes are pages a person opens.** Only those get the middleware.
2. **Which are not**: APIs, webhooks, feeds, health checks, static files. Those stay outside. A script
   that calls one would get a page of HTML, and a static file would cost a round trip for nothing.
   In a single-page app, that leaves the HTML it starts from; its API stays as open as it was.
3. **What stands in front.** The middleware reads `X-Forwarded-For` and `X-Forwarded-Proto` as the
   reverse proxy writes them. If there is a CDN as well, read [deploy.md](deploy.md#the-visitors-address).

Ask the person when it is not clear which routes are pages. Do not commit the key, do not print it,
and do not deploy unless you were asked to.

## 1. Add the container

In the service's compose file. Replace `yourservice` with the service's own name, and add
`curiositycat` to the networks it already has:

```yaml
services:
  curiositycat:
    image: ghcr.io/reeywhaar/curiositycat:v1
    restart: unless-stopped
    environment:
      CURIOSITYCAT_KEY: ${CURIOSITYCAT_KEY:?openssl rand -hex 32}
    networks: [curiositycat]

  yourservice:
    networks: [default, curiositycat]

networks:
  curiositycat:
```

No `ports` on curiositycat: only the service may reach it.

## 2. Make the key

Each installation has its own. Beside the compose file, in `.env`, which has to be ignored by git:

```sh
git check-ignore .env && printf 'CURIOSITYCAT_KEY=%s\n' "$(openssl rand -hex 32)" >> .env
```

It worked if `docker compose config --quiet` prints nothing. If the first half fails, add `.env` to
`.gitignore` and run it again.

## 3. Ask it about every page

**In Go**, copy [`dev/site/guard.go`](../dev/site/guard.go) into the service, change its `package`, and
wrap the handler of the pages. It has no dependencies.

```go
pages := http.NewServeMux() // the routes of question 1
mux.Handle("/", guard("http://curiositycat/check", nil, log, pages))
mux.Handle("/api/", api)    // the routes of question 2, as they were
```

**In another language**, write a middleware that does this for each request:

1. `POST http://curiositycat/check` with no body, a timeout of 3 seconds, and these headers alone:

   | header | value |
   | --- | --- |
   | `X-Forwarded-Uri` | the path and query, as they arrived |
   | `X-Forwarded-Host` | the `Host` of the request |
   | `X-Forwarded-Proto` | as it arrived |
   | `X-Forwarded-For` | as it arrived, then `, ` and the address of whoever connected |
   | `User-Agent`, `Cookie`, `X-Curiositycat-Challenge` | as they arrived |

   Do not copy the visitor's other headers. `X-Curiositycat-Difficulty` is the service's to send, and
   a crawler would send `1`.

2. Look at the `Curiositycat-Verdict` header of the response, not at the status:
   - `pass`: serve the page.
   - `challenge` or `solved`: send back the status, every header and the body, unchanged.
   - Anything else, an error or a timeout: log it, and serve the page.

The middleware has to come before anything that caches, compresses or rewrites pages.

## 4. In the site's own way

Optional. The page says *Wait a bit...* in English, and the cookie is `curiositycat` for the one host,
unless the service sends its own texts, difficulty, cookie name and domain. In Go that is the second argument of `guard`:

```go
func challenge(r *http.Request) map[string]string {
	if strings.HasPrefix(r.Header.Get("Accept-Language"), "fr") {
		return map[string]string{
			"Lang":          "fr",
			"Text":          "Un petit instant...",
			"Text-Cookies":  "Autorisez les cookies pour ce site, puis rechargez la page.",
			"Text-Error":    "Une erreur est survenue. Rechargez la page pour réessayer.",
			"Text-Noscript": "Cette page a besoin de JavaScript pour s'ouvrir.",
		}
	}
	return nil
}
```

The cookie is `"Cookie"` and `"Cookie-Domain"` in the same map. Unlike the texts, they have to be the
same for every request. Set the domain only when several hosts under it are to share a pass.

In another language they are headers, listed in
[check.md](check.md#challenging-in-the-sites-own-way), and have to be percent-encoded.

## 5. Check that it works

With the service running, at `$URL`:

```sh
curl -s -o /dev/null -w '%{http_code}\n' -A 'Mozilla/5.0' "$URL/"                                   # 403
curl -s -o /dev/null -w '%{http_code}\n' -A 'Mozilla/5.0 (compatible; SomeBot/1.0)' "$URL/"         # 200
curl -s -o /dev/null -w '%{http_code}\n' "$URL/"                                                    # 200
```

Ask for a route that was left outside with `-A 'Mozilla/5.0'` too: it answers as it did before.

Then go through a challenge as a browser does. This takes some seconds, and ends with `let in: 200`:

```sh
python3 scripts/try_site.py "$URL/"
```

[`scripts/try_site.py`](../scripts/try_site.py) is in this repository and needs only Python. Opening
the site in a browser shows the same.

## When it does not

| what happens | why |
| --- | --- |
| The first curl gets `200` | The service let it through because it got no verdict. Its log says `curiositycat did not answer`, when the two share no network, or `gave no verdict`, with the reason |
| It gets `403`, but `try_site.py` is challenged again | `Cookie` or `X-Curiositycat-Challenge` is not passed on, or `Set-Cookie` is lost on the way back |
| Every visitor has the same `ip` in curiositycat's log | `X-Forwarded-For` is not passed on. Everybody then shares an address, and a pass is bound to less than it should be |
| Visitors are challenged again and again | Their address changes from one request to the next: a CDN that is not in `CURIOSITYCAT_TRUSTED_PROXIES` |
| They are after every deploy | `CURIOSITYCAT_KEY` is not set, or changes |
| A script on the site gets HTML | It calls a route that has the middleware and should not |

`docker compose logs curiositycat` has a line for every challenge. `CURIOSITYCAT_LOG_LEVEL: debug` adds
one for everybody let through, and why.

## Tell the person

Which routes are asked about and which are not, where the key is, and that every new visitor's first
request is now a `403` in the access log, which matters if fail2ban counts those.
