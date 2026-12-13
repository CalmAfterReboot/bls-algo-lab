# SysAlgo

A Go reference repository and an offline lab for 87 algorithms that production infrastructure actually runs: rate limiters, prefix tries, AEADs, Merkle logs, LSM trees, Raft quorums, sketches, diff, erasure codes, caches and schedulers. Every algorithm is a small, tested, standard-library-only package with a runnable caller example, plus an adapter to the vetted library you would use in production.

Open **`lab/index.html`** in a browser (no server, no network needed) to browse the catalogue, read the code, and run ten interactive sandboxes and 22 incident drills.

## Quick start

```sh
# REVERSIBLE: rewrites go.mod/go.sum and downloads modules (verified against sum.golang.org)
make tidy
# READ-ONLY: gofmt, vet, race tests, generated files current
make verify
# REVERSIBLE: local demo service on 127.0.0.1:8080 until Ctrl-C; lab use only
export LAB_WEBHOOK_SECRET="$(openssl rand -hex 32)"
go run ./cmd/labserver -lab ./lab            # stdlib wiring
go run -tags adapters ./cmd/labserver -lab ./lab   # library wiring
```

Needs Go 1.26 or later (`go.mod` pins toolchain go1.27.4). Read [docs/VERIFICATION.md](docs/VERIFICATION.md) first: the stdlib packages were compiled and tested; the adapters and heavy modules were checked against library source but **not compiled** before shipping, and `go.sum` is not included.

## Layout

```
sysalgo/
  go.mod  go.work  Makefile
  catalog/                 catalogue data: one JSON file per domain, libraries, research sources, drills
  internal/<domain>/<algo>/
      <algo>.go            the algorithm, stdlib only, with a package doc that explains it
      <algo>_test.go       tests, a runnable Example (the caller), fuzz targets for parsers and codecs
      adapters/<lib>/      the same interface backed by a vetted library
  internal/<domain>/README.md   generated: explanation, steps, uses, failure modes, library, sources
  internal/platform/       injected Clock and Rand
  heavy/<name>/            separate modules for big dependencies: pebble, bleve, temporal, etcd, hashicorp, openfga, openbao
  cmd/labserver/           a realistic service that wires several packages together
  tools/gencat/            generates the READMEs, docs/CATALOG.md, docs/ADAPTERS.md and lab/index.html
  lab/index.html           generated offline lab
  docs/                    CODE-STANDARDS, VERIFICATION, CATALOG, ADAPTERS
```

## Domains

| Domain | Algorithms | Read |
|---|---|---|
| Networking & traffic control | 10 | [internal/networking](internal/networking/README.md) |
| Cybersecurity & cryptography | 18 | [internal/security](internal/security/README.md) |
| Identity, access & graphs | 7 | [internal/graphs](internal/graphs/README.md) |
| Storage engines & indexing | 9 | [internal/storage](internal/storage/README.md) |
| Distributed systems & consensus | 10 | [internal/distributed](internal/distributed/README.md) |
| Parsing, streaming & telemetry | 7 | [internal/telemetry](internal/telemetry/README.md) |
| CI/CD & pipelines | 7 | [internal/pipelines](internal/pipelines/README.md) |
| Compression & wire efficiency | 9 | [internal/compression](internal/compression/README.md) |
| Runtime optimisation & scheduling | 10 | [internal/optimisation](internal/optimisation/README.md) |

Full index: [docs/CATALOG.md](docs/CATALOG.md). Each entry is marked **kept** (from the original draft), **fixed** (the draft was wrong or unsafe; the change note says how) or **new**.

## How each algorithm is presented

1. **Explanation and step-by-step mechanics**: the package doc comment and the catalogue's steps, rendered into the domain README and the lab.
2. **Where it is used and how it fails**: use cases and production or security failure modes, most of which the code defends against (bounded maps, fail-closed parsing, constant-time checks, replay caches, decompression limits).
3. **A real Go example**: the stdlib implementation, an `Example` that shows how a service calls it, and an adapter to the production library, each pinned to a checked version.

## Code standards

Small consumer-owned interfaces, constructor injection, `context.Context` on anything that blocks, no package-level variables (errors are typed constants), injected clocks and randomness, explicit bounds on every input-driven structure, `_linux.go`/`_other.go` splits for OS-specific code. Details and rationale: [docs/CODE-STANDARDS.md](docs/CODE-STANDARDS.md).

Swapping an implementation is a one-file change at the composition root: `cmd/labserver/wire_default.go` (stdlib) and `wire_adapters.go` (libraries, `-tags adapters`) provide the same constructors.

## The realistic caller: cmd/labserver

| Endpoint | What it exercises |
|---|---|
| every request | IP blocklist (LPM trie, 403) then per-client token bucket (429), JSON access log via injected `slog` |
| `GET /v1/ioc/check?ip=` / `?domain=` | LPM lookup; Bloom filter screen confirmed against the exact set |
| `POST /hooks` | HMAC-SHA256 signature with timestamp tolerance, replay cache and body cap |
| `GET /v1/profile/{id}` | W-TinyLFU cache, then singleflight, then full-jitter retry, then circuit breaker, then the upstream |
| `GET /lab/` | the lab, served through `os.Root` so paths cannot escape the directory |

It listens on loopback by default, reads the webhook secret from an environment variable (never a flag), never trusts `X-Forwarded-For`, and sets server timeouts. It is a teaching service: do not expose it to the internet.

## Changes from the approved plan

- Adapters are sub-packages inside the core module rather than separate modules; only the heavy dependencies get their own modules. One `go.mod` and one `go.sum`; a binary that does not import an adapter does not compile or link its library.
- Examples and fuzz targets live in each package's `_test.go` file instead of separate `example_test.go` and `fuzz_test.go` files.
- 87 entries instead of the draft's 84: two merges (fuzzy hashing into look-alike detection, ring buffer into buffer pooling) and five additions (GCRA, jump and rendezvous hashing, erasure coding, CRC-32C/xxHash, hierarchical timing wheels).

## Regenerating

Edit `catalog/*.json` or a package doc comment, then run `make lab` (or `go run ./tools/gencat`). `make verify` fails if the generated files are stale. The generator also refuses a package without a catalogue entry or an `Example`, a library missing from `catalog/libraries.json`, or an adapter path that does not exist.

## Licence

No licence is set for this repository's own code yet; add one before publishing. Third-party licences are listed in [docs/VERIFICATION.md](docs/VERIFICATION.md).
