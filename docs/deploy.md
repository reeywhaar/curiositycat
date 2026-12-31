# Deploy

One image, one port, no volume.

```
ghcr.io/reeywhaar/curiositycat:v1
```

| Tag | What it is |
|---|---|
| `:v1` | this curiositycat, fixes included: what a deployment pins to |
| `:latest` | whatever was published last |

A push to `main` that passes the tests publishes both. A change that breaks the services asking it
would go out as `:v2`.

It listens on `:80` inside the container, always. The environment is in the
[README](../README.md#configuration); a value that cannot be read stops the start.

## Keep it private

Publish no port. curiositycat believes `X-Forwarded-For` from any private address, because the
service asking is on a Docker network. Anyone who could reach it directly from such an address could
choose which address a pass is for.

## The visitor's address

`X-Forwarded-For` is read from the right, past every trusted proxy, to the first address that is not
one. By default the private ranges are trusted, which covers a service, and a proxy in front of it.

A CDN in front needs its ranges in `CURIOSITYCAT_TRUSTED_PROXIES`, beside `private`, and in the
trusted proxies of whatever stands between it and the service. Without them every visitor has the
CDN's address, which changes from one request to the next, and each change is another challenge.

## The key

```sh
openssl rand -hex 32
```

`CURIOSITYCAT_KEY` is the instance's own, 32 characters or more, and signs what visitors carry.
Whoever has it can write a pass.

Without one, a new key is made at every start: harmless, but a restart challenges everyone again.
Several curiositycats behind one site need the same one.

One curiositycat can serve many sites. A pass is good on the site it was earned on and no other,
unless the service [shares it across a domain](check.md#challenging-in-the-sites-own-way).

## When it is down

The middleware in [`dev/site/guard.go`](../dev/site/guard.go) lets everyone in and logs an error.

## Logs

JSON lines on stdout.

| message | level | |
| --- | --- | --- |
| `challenged` | info | Somebody got the page |
| `solved` | info | Somebody came back with the right answer, `tookMs` milliseconds after the page was sent. Loading the page counts too |
| `refused` | warn | Somebody came back with a wrong one, and `why`. Info when it only took too long |
| `passed` | debug | Somebody was let through, and `why` |
| `bad request` | warn | A service sent something curiositycat cannot read, and got a `400`. `why` names the header, and `service` is its address |

All but `bad request` have the visitor's `ip`, `host`, `path` without its query, and `ua`. An
address that is challenged over and over and never solves is a crawler in disguise. One `passed` with
`says it is a bot` gave its name, in `ua`, to be refused or limited by.

## fail2ban

Every new visitor's first request is a `403` in the site's access log. A jail that counts `403`s would
ban people for arriving. The challenge's has a `Curiositycat-Verdict: challenge` response header, to
leave it out by.
