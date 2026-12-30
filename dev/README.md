# The dev run

```sh
./scripts/run_dev.sh
```

Then http://localhost:8080. Ctrl-C stops it.

Two containers, built from the checkout:

- **site**, a few pages and a form, with the middleware of [site/guard.go](site/guard.go) around
  them. It is what a browser opens.
- **curiositycat**, which only the site reaches. It logs every verdict.

*Tear up my pass* takes the cookie away, to be challenged again. So does a
restart, since every run makes up a new key.

| variable | default | |
| --- | --- | --- |
| `DEV_PORT` | `8080` | The port on localhost |
| `CURIOSITYCAT_KEY` | made up | Set, a pass outlives a restart |
| `DEV_DIFFICULTY` | curiositycat's | What the site asks for. `20` leaves some five seconds to look at the page |
| `DEV_TEXT` | curiositycat's | What the site has the page say, as `DEV_TEXT='Un petit instant...'` |
| `DEV_COOKIE`, `DEV_COOKIE_DOMAIN` | `curiositycat`, none | The name and the domain of the cookie |

From a shell, curl is let in under its own name and challenged under a browser's:

```sh
curl -i localhost:8080
curl -i -A 'Mozilla/5.0' localhost:8080
```
