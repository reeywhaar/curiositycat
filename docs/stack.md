# Stack

| what | version | why |
| --- | --- | --- |
| Go | 1.27 | — |
| `net/http`, `log/slog` | stdlib | The server and its log |
| `crypto/hmac`, `crypto/sha256` | stdlib | Signing, and checking a solution |
| `github.com/spf13/cobra` | v1.10.2 | `serve`, `healthcheck`, `version`, as in the sibling projects |

One direct dependency. The page is plain HTML, CSS and JavaScript, with no build step.

## Not used, deliberately

- **No database, no cache server.** What a visitor carries is signed. The one thing kept in memory
  is what DNS said about crawlers, and losing it costs a lookup.
- **No config file.** Five environment variables.
- **No templating.** The page has one hole in it, and what goes in is digits, dots and hex.
