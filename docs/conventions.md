# Conventions

## Words

| word | meaning |
| --- | --- |
| **visitor** | Whoever is asking the site for something: a host, an address and a user agent |
| **service** | What asks for a verdict, and serves the visitor or relays |
| **verdict** | What curiositycat says about one request: pass, challenge or solved |
| **challenge** | What a visitor is given to solve |
| **answer** | The challenge and the 16 nonces that solve it, brought back in a header |
| **pass** | What a right answer earns, and the cookie it is in |

## Commit messages

One line, no body, no trailers. A full sentence saying what the change accomplishes: capitalized, no
trailing period, no prefix.

```
Bind an IPv6 visitor to its /64, so a browser changing its own address keeps its pass
```

## Comments

They say why, never what, and only where the obvious version is wrong. Once: not again in the test
and the caller.

## Go

- `gofmt` clean; CI fails on anything it would rewrite.
- Tests beside sources as `*_test.go`.
- Injectable clocks: a constructor takes `now func() time.Time`, so tests drive expiry without
  sleeping.
- `main.go` pins `time.Local = time.UTC`. Everything logged is UTC.
