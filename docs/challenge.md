# The challenge

Find 16 different numbers that each make this hash begin with enough zero bits:

```
sha256("<challenge>:<nonce>")
```

A challenge is `expiry.difficulty.signature`: Unix milliseconds, the number of zero bits, and an
HMAC-SHA256 in hex. A nonce is decimal, up to 16 digits. To check one by hand:

```sh
printf %s "$challenge:$nonce" | sha256sum
```

Sixteen, because the search for one is luck: with an average of two seconds, only four visitors in
ten would wait between one and three, and one in a hundred more than nine. The luck of sixteen evens
out, and nearly everybody waits between half the average and twice it.

## How hard

`CURIOSITYCAT_DIFFICULTY` counts zero **bits**. Anubis counts zero hex digits, which are four bits
each, and asks for one hash and not sixteen, so the numbers do not compare directly. By the work:

| difficulty | tries on average | Anubis would call it | this page, on a fast laptop |
| --- | --- | --- | --- |
| 16 | 1 million | 5 | 0.4 s |
| 17 | 2 million | 5.25 | 0.7 s |
| **18** | 4 million | 5.5 | 1.4 s |
| 19 | 8 million | 5.75 | 2.5 s |
| 20 | 17 million | 6 | 5 s |

18 and 19 were measured in Chrome on an Apple silicon Mac, and the others follow from them. A slower
device takes as many times longer as it is slower, so an old phone may need ten seconds at 18.

Native code on the same Mac did 6.4 million tries a second on one core, about twice what the page
does with its four workers: two thirds of a second for a challenge at 18. More difficulty is
therefore paid mostly by visitors. What makes pretending expensive is how often the challenge is
met, once for every address and user agent, and all that has to be built to meet it.

## The page

One file, [`internal/gate/page.html`](../internal/gate/page.html), with its style and scripts in
it. Whatever else it asked the site for would be answered with another challenge.

- **SHA-256 is written out** in the page. `crypto.subtle` exists only over https, and returns a
  promise for every hash. A test runs the page's solver in node against the server's check, since a
  mistake there would leave every visitor at the spinner.
- **It works in workers**, which keep their speed in a background tab.
- **It gives up when three solved challenges in a row were each followed by another**, and asks for
  cookies to be allowed. A browser that
  keeps none would otherwise solve for ever.
- **The solution goes in a header**, `X-Curiositycat-Challenge: <challenge>:<nonce>,<nonce>,…`, on a
  `GET` of the page's own address. No address on the site is curiositycat's, nothing of it is in an access
  log's paths, and there is no way back to check, since the page never left. A `GET` and not a
  `POST`: a service that finds curiositycat down lets the request through, to a handler that did not
  expect one.
- **Then it reloads.** The query, the fragment and the history stay as they were, and a form that was
  posted without a pass is posted again by the browser.

## The pass

A cookie, `curiositycat` unless the service [names it otherwise](check.md#challenging-in-the-sites-own-way),
holding `expiry.signature`.

It is set by the response to the answer and not by the page's script. Safari keeps a cookie that a
script set for seven days at most, and a pass lasts thirty. That also lets it be `HttpOnly`.

It holds up to four passes, the newest first, with `_` between them. A browser goes from Wi-Fi to
mobile data and back, and from IPv4 to IPv6 as it likes, and with room for one pass each move would
replace the one the next move needs.

## What they are bound to

The signature covers the host, or the domain when the cookie is shared by one, the address and the
user agent, so neither a challenge nor a pass is any good to another visitor. An IPv6 address counts as its /64, since a browser changes the rest by
itself.

The price is that a phone is challenged once on each network it uses, and a browser again after an
update. Mostly nobody notices. A script on an open page, calling a path that is asked
about, gets a `403` until the page is reloaded.

Nothing is stored, so one pass cannot be withdrawn. Changing `CURIOSITYCAT_KEY` withdraws all of
them.
