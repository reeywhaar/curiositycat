# The check

`/check` is the one endpoint. A service asks it about a request before answering that request, and
gets a verdict.

## What is sent

`POST`, with no body, over a Docker network the two share. The service writes the request itself, and
does not pass on the visitor's headers wholesale: a crawler would send `X-Curiositycat-Difficulty: 1`.

| header | |
| --- | --- |
| `X-Forwarded-Uri` | What the visitor asked for, path and query. Without it the answer is a `400` |
| `X-Forwarded-Host` | The site. A pass for one site is not good on another |
| `X-Forwarded-For` | The chain as it arrived, with whoever connected to the service added last |
| `X-Forwarded-Proto` | `https` marks the cookie `Secure` |
| `User-Agent`, `Cookie`, `X-Curiositycat-Challenge` | The visitor's own, unchanged |

## Challenging in the site's own way

These are optional, and what is missing is curiositycat's own.

| header | default | |
| --- | --- | --- |
| `X-Curiositycat-Difficulty` | `CURIOSITYCAT_DIFFICULTY` | 1 to 32, see [how hard that is](challenge.md#how-hard) |
| `X-Curiositycat-Text` | Wait a bit... | Under the spinner, and the tab's title |
| `X-Curiositycat-Text-Cookies` | Allow cookies for this site, then reload the page. | Where no cookie is kept |
| `X-Curiositycat-Text-Error` | Something went wrong. Reload the page to try again. | |
| `X-Curiositycat-Text-Noscript` | This page needs JavaScript to open. | |
| `X-Curiositycat-Cookie` | curiositycat | The name of the cookie |
| `X-Curiositycat-Cookie-Domain` | none: the host alone | `example.com` shares the pass with every host under it |
| `X-Curiositycat-Lang` | en | The language of the page, for screen readers and translators |

The values are **percent-encoded UTF-8**: `url.PathEscape` in Go, `encodeURIComponent` in JavaScript,
`quote` in Python. Many HTTP clients refuse or mangle anything else in a header. The texts
are text and not HTML, and are escaped.

A value that cannot be read is a `400` that names the header, on every request until it is fixed.

The cookie has to be the same on every check, or a pass that was given is not found. Every service
that is to share one across a domain sends the same name and domain, to a curiositycat with the same
key. A host outside the domain gets a cookie of its own, and a warning in the log: a browser would
refuse the shared one.

A pass is for the whole site, however hard the challenge was that earned it: a harder one on `/login`
does nothing about a visitor who solved an easier one on the front page.

## What comes back

`Curiositycat-Verdict` names it.

| verdict | status | what the service does |
| --- | --- | --- |
| `pass` | `204` | Answers the visitor itself |
| `challenge` | `403` | Relays the status, the headers and the body: the page |
| `solved` | `200` | Relays it the same way: the cookie, and no body |
| none | any | Something is wrong. Better to answer the visitor than to be down |

The page solves its challenge, asks for its own address again with the solution in
`X-Curiositycat-Challenge`, and reloads. So the service needs no route for the answer: it asks about
that request like any other, and relays what it gets.

A wrong answer is a `challenge`, like no answer at all.

## Who is let through

In this order:

1. **A good pass.**
2. **`/robots.txt` and `/.well-known/`.** A crawler has to be able to read that it is unwelcome,
   and certificates are issued through the other. The path is cleaned first, so `/.well-known/../page`
   is `/page`.
3. **A user agent without `Mozilla`.** Every browser's has it, and so does everything dressed as
   one. An empty user agent is taken for a disguise too, and is challenged.
4. **A search engine's crawler.** Google, Bing, Yandex and Apple. Sites make way for these names, so
   they are worth stealing, and are the only ones not taken at their word. The user agent is checked
   against the address: its reverse DNS is under the engine's domain, and that name leads back to it.
   The first request from an address may wait up to two seconds for DNS; the answer is kept for a day,
   a refusal for an hour, a failure of DNS for a minute.
5. **Anything else that says it is a bot.** Any one of these is enough:
   - a word ending in `bot`, or `crawler`, `spider` or `preview` anywhere;
   - a link or an e-mail address;
   - `compatible;` before its name, as in `Mozilla/5.0 (compatible; Something/1.0)`. Old Internet
     Explorer wrote that too, and is still a browser.

   This covers the link previews of chats and social networks. It is what the whole thing is for, so
   it has to be cheaper than pretending.

Everything else is challenged, with a `403` rather than a `200`, so nothing keeps the page as the
site's own.

## What not to ask about

APIs, webhooks, feeds and anything a script fetches: whoever calls gets a page where it expects
something else. A browser's preflight `OPTIONS` never carries a cookie, so a cross-origin API behind
the check does not work at all. Put the middleware around the pages only.
