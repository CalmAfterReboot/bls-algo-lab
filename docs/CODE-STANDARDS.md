# Code standards

These rules apply to every package in this repository. Reviews reject code that breaks them.

| Rule | How it shows up in the code |
|---|---|
| **Small, consumer-owned interfaces** | Each package declares the one- or two-method interface it *consumes* (`Clock`, `Rand`, `Store`, `KeyWrapper`, `Table`…). Implementations live elsewhere and satisfy it implicitly. Vetted libraries plug in through `*/adapters/<lib>` packages that implement those interfaces. |
| **Constructor dependency injection** | `New(deps…, Config) (*T, error)` validates configuration and fails closed. Nothing reaches for a global logger, clock, random source or HTTP client. |
| **Zero package-level globals** | No `var` at package scope (not even sentinel errors or compiled regexps). Errors are typed constants (`const ErrX = Error("…")`) so `errors.Is` still works. Regexps, tables and seeds are built in constructors. The only exception is `adapters/` code that must reference a library's exported variable (for example `pebble.Sync`). |
| **`context.Context`** | First parameter of anything that blocks, does I/O, waits on a lock or runs long enough to be cancelled. Never stored in a struct. Pure, bounded computations (Levenshtein, varint) take no context. |
| **Deterministic time and randomness** | Time-dependent code takes a `Clock`; random code takes a `Rand`. Tests use `internal/platform/clock.Fake` and seeded PCG sources. `*math/rand/v2.Rand` is not goroutine-safe, so shared sources go through `randx.Locked`. |
| **Bounded resources** | Every cache, map keyed by client input, buffer, queue, decoder and graph traversal has an explicit cap. Exceeding it returns an error instead of growing without limit. |
| **OS portability** | `path/filepath` for paths. Platform-specific code sits in `_linux.go` / `_other.go` files with `//go:build` constraints and a portable fallback (see `syncookies`). There are no shell-outs. |
| **Errors** | Wrap with `%w`; callers use `errors.Is` / `errors.As`. Messages start with the package name. |
| **Tests** | Table tests, plus one `Example…` function per package showing how a real service wires the type. Parsers and codecs get `Fuzz…` targets. Examples and fuzz targets live in `<pkg>_test.go` (external `_test` package) rather than separate `example_test.go` / `fuzz_test.go` files, to keep the tree small. |
| **Security defaults** | Constant-time comparison for secrets, crypto/rand for anything secret, fail-closed validation, and size limits on untrusted input. |

## When a vetted library and an in-repo implementation both exist

The in-repo implementation is the readable, tested reference that shows how the algorithm works under the hood. For production, prefer the adapter that wraps the vetted library unless the in-repo package says otherwise. Both satisfy the same interface, so switching is a one-line change at the composition root (see `cmd/labserver/wire_*.go`).

## Sources for these rules

The sources below are listed as references only. They were **not** opened in the session that built this repository, so confirm the anchors before relying on them.

- Effective Go — https://go.dev/doc/effective_go
- Go Code Review Comments (Interfaces; Contexts) — https://go.dev/wiki/CodeReviewComments
- Google Go Style Guide — https://google.github.io/styleguide/go/
- Uber Go Style Guide — https://github.com/uber-go/guide
- Organising a Go module — https://go.dev/doc/modules/layout
- Go fuzzing — https://go.dev/doc/security/fuzz
