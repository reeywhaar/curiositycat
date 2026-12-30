# curiositycat

A sidecar that provides a challenge to distinguish crawlers from users.

## Contents

- [Why](#why)
- [How it works](#how-it-works)
- [Run it](#run-it)
- [Change the page, the difficulty or the cookie](#change-the-page-the-difficulty-or-the-cookie)
- [Who gets a challenge](#who-gets-a-challenge)
- [What it can't do](#what-it-cant-do)
- [Configuration](#configuration)
- [Development](#development)
- [License](#license)
- **[Setup guide](docs/setup.md)**: step by step, ready to give to an agent
- More details in [docs/](docs/): [check endpoint](docs/check.md),
  [challenge](docs/challenge.md), [deploy](docs/deploy.md)

## Why

Many crawlers pretend to be Firefox or Chrome. They load every page of your site, and you can't
block them, because they look like real people.

curiositycat gives them a choice:

- **Be honest.** A bot that says it is a bot gets in. Now you know its name, and you can block it or
  slow it down.
- **Keep pretending.** Then it has to solve a challenge, like any browser.

Real people see a small "Wait a bit..." page for a second or two. Then a cookie lets them in for a
month.

## How it works

```
browser ──▶ your service ──POST /check──▶ curiositycat
```

1. Someone opens a page. Your service asks curiositycat about the request.
2. For a new visitor, curiositycat returns the "Wait a bit..." page. Your service shows it.
3. The page solves the challenge in the background and gets a cookie.
4. The page reloads, and the visitor sees your site.

The cookie works only for the same site, IP address and browser. On a new network, the visitor solves
a new challenge.

curiositycat needs no database, no volume and no extra routes on your site.

## Run it

Want an agent to do it? Give it [docs/setup.md](docs/setup.md).

Add curiositycat to your compose file:

```yaml
services:
  curiositycat:
    image: ghcr.io/reeywhaar/curiositycat:v1
    restart: unless-stopped
    environment:
      CURIOSITYCAT_KEY: ${CURIOSITYCAT_KEY} # make one with: openssl rand -hex 32
    networks: [curiositycat]

  yourservice:
    # …
    networks: [default, curiositycat]

networks:
  curiositycat:
```

Don't publish its port. Only your service talks to it.

Then copy [`dev/site/guard.go`](dev/site/guard.go) into your service and wrap your pages with it:

```go
http.Handle("/", guard("http://curiositycat/check", nil, log, pages))
```

If curiositycat is down, your site stays open.

Wrap only the routes that serve pages. Leave out:

- **Assets**, like images, CSS and JavaScript. Checking each one only slows the page down.
- **Your API.** Its clients expect JSON, not a web page.

Not using Go? [docs/setup.md](docs/setup.md#3-ask-it-about-every-page) explains what the middleware
does, so you can write your own.

## Change the page, the difficulty or the cookie

Your service can choose these for each visitor. Pass a function instead of `nil`:

```go
func challenge(r *http.Request) map[string]string {
	settings := map[string]string{
		"Difficulty":    "17",
		"Cookie":        "seen",
		"Cookie-Domain": "example.com", // one cookie for all subdomains
	}
	if strings.HasPrefix(r.Header.Get("Accept-Language"), "fr") {
		settings["Lang"] = "fr"
		settings["Text"] = "Un petit instant..."
	}
	return settings
}
```

Everything is optional. The [full list](docs/check.md#challenging-in-the-sites-own-way) is in the docs.

## Who gets a challenge

| Visitor | |
| --- | --- |
| Browsers, and bots that pretend to be one | challenge |
| Anyone who already has the cookie | gets in |
| Bots that say so, like `Mozilla/5.0 (compatible; GPTBot/1.1; +https://…)` | get in |
| Link previews in chats and social networks, like Teams or Bluesky | get in |
| curl, feed readers, monitoring: no `Mozilla` in the user agent | get in |
| Google, Bing, Yandex and Apple crawlers | get in, if their IP address is really theirs |

`/robots.txt` and `/.well-known/` are open to everyone.

curiositycat never blocks an honest bot. That part is up to you.

## What it can't do

- **It won't stop a bot that runs a real browser.** Such a bot solves the challenge like a person.
- **It won't make a bot pay for every page.** With one IP address, a bot solves one challenge a month.
  With a thousand addresses, it solves a thousand.
- **A higher difficulty won't fix that.** A server solves the default challenge in under a second. An
  old phone may need ten.

## Configuration

| Variable | Default | |
| --- | --- | --- |
| `CURIOSITYCAT_KEY` | random | Signs the cookies. Set your own, or every restart challenges everyone again |
| `CURIOSITYCAT_DIFFICULTY` | `18` | From 1 to 32. Each step doubles the work. 18 takes about 1.4 s on a fast laptop. [More about difficulty](docs/challenge.md#how-hard) |
| `CURIOSITYCAT_PASS_TTL` | `720h` | How long the cookie lasts |
| `CURIOSITYCAT_TRUSTED_PROXIES` | `private` | Which proxies to trust for the visitor's IP address. Add your CDN here, if you have one |
| `CURIOSITYCAT_LOG_LEVEL` | `info` | `debug` also shows who got in, and why |

## Development

```sh
./scripts/run_dev.sh   # a demo site behind curiositycat, on http://localhost:8080
go test ./...
```

More in [dev/README.md](dev/README.md).

## License

MIT. See [LICENSE](LICENSE).
