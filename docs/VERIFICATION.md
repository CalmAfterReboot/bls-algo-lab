# Verification

What was checked, how, and what is still open. Observations are separated from claims that rest on someone else's work.

## Summary

| Part | How it was checked | Result |
|---|---|---|
| 87 algorithm packages under `internal/` (stdlib only) | `gofmt -l`, `go vet ./...`, `go test -race -count=1 ./...` on Go 1.24.7 linux/amd64 | Pass (89 test packages including `cmd/labserver` and `tools/gencat`) |
| Runnable caller examples | One `Example…` per package with `// Output:`; `tools/gencat` refuses a package without one | Pass |
| Fuzz targets (9) | `go test -fuzz` for 5–8 s each: gorilla, rsyncdelta, lpm, myersdiff, ahocorasick, lexer, varint, contentaddr, checksum | No failures in those runs (short runs; use `make fuzz FUZZTIME=5m` for more) |
| `cmd/labserver` (stdlib wiring) | `httptest` tests plus a real listener on 127.0.0.1:0 with shutdown | Pass |
| Generated docs and lab | `gencat -check` (generated files match sources); headless Chrome 153 at 1280 px and 400 px: every view, every sandbox, the detail dialog | No script errors; no sideways scroll; the only failed request was Google Fonts (sandbox offline), which falls back to system fonts |
| 39 library adapters under `*/adapters/*` | Every library call checked against the library's source at the pinned tag (file:line in each adapter's doc comment; consolidated in [ADAPTERS.md](ADAPTERS.md)) | **Not compiled** (see below) |
| 7 heavy sub-modules under `heavy/` | Same: calls checked against Pebble, Bleve, Temporal, etcd, raft, memberlist, OpenFGA and OpenBao source at the tags below | **Not compiled** |
| `cmd/labserver` with `-tags adapters` | Source-checked only | **Not compiled** |

## Why some parts were not compiled

- **Toolchain.** `go.mod` declares `go 1.26.0` with `toolchain go1.27.4` (the research task's recommendation, see Sources). The sandbox had Go 1.24.7 only. Building Go 1.27.4 from source was blocked by the sandbox's permissions and was not attempted another way. The stdlib packages were therefore tested on 1.24.7 with the `go` directive lowered **in a throwaway copy only**; the shipped `go.mod` is unchanged.
- **Modules.** The module proxy was unreachable from the sandbox (observed: `lookup proxy.golang.org ... no such host`), and fetching modules directly with checksum verification turned off was blocked by permissions, correctly. So the adapters and heavy modules were checked by reading library source from shallow clones at the pinned tags instead of compiling, and **`go.sum` is not shipped**. Run `make tidy` so the go command downloads the modules and verifies them against sum.golang.org.

## Finish the verification on your machine

These run against the repository only; nothing touches any other system.

```sh
# REVERSIBLE: rewrites go.mod/go.sum (review with git diff; undo with git checkout); downloads modules
make tidy
# READ-ONLY: gofmt, vet (both wirings), race tests, generated files current
make verify
# READ-ONLY: heavy sub-modules (etcd test needs ETCD_ENDPOINTS pointing at a disposable lab etcd)
make heavy-verify
# READ-ONLY: needs govulncheck installed
make vuln
```

If `make verify` fails only in `-tags adapters` or `make heavy-verify` fails, the cause is in an adapter that was source-checked but never compiled: treat it as a defect here, not in the library.

## Libraries

Versions are the newest tags found upstream on 2026-11-25. Licences were read from each repository's LICENSE file; commit dates from the tagged commit. Generated per-adapter detail: [ADAPTERS.md](ADAPTERS.md).

| Module | Version | Commit date | Licence | Required by |
|---|---|---|---|---|
| github.com/HdrHistogram/hdrhistogram-go | v1.4.0 | 2026-10-08 | MIT | core |
| github.com/Masterminds/semver/v3 | v3.5.0 | 2026-04-30 | MIT | core |
| github.com/RoaringBitmap/roaring/v2 | v2.30.0 | 2026-10-19 | Apache-2.0 | core |
| github.com/aclements/go-moremath | v0.0.0-20241023150245-c8bbc672ef66 | 2024-10-23 | BSD-3-Clause | core |
| github.com/agnivade/levenshtein | v1.2.2 | 2026-10-17 | MIT | core |
| github.com/andybalholm/brotli | v1.3.0 | 2026-11-09 | MIT | core |
| github.com/axiomhq/hyperloglog | v0.3.0 | 2026-09-14 | MIT | core |
| github.com/bits-and-blooms/bloom/v3 | v3.7.2 | 2026-11-19 | BSD-2-Clause | core |
| github.com/buraksezer/consistent | v1.1.0 | 2026-08-29 | MIT | core |
| github.com/cenkalti/backoff/v7 | v7.0.3 | 2026-11-01 | MIT | core |
| github.com/cespare/xxhash/v2 | v2.3.0 | 2024-04-04 | MIT | core |
| github.com/cloudflare/ahocorasick | v0.0.0-20240916140611-054963ec9396 | 2024-09-16 | BSD-3-Clause | core |
| github.com/gaissmai/bart | v0.30.0 | 2026-09-21 | MIT | core |
| github.com/klauspost/compress | v1.20.5 | 2026-11-19 | Apache-2.0 | core |
| github.com/klauspost/reedsolomon | v1.14.2 | 2026-08-12 | MIT | core |
| github.com/maypok86/otter/v2 | v2.4.0 | 2026-10-20 | Apache-2.0 | core |
| github.com/oklog/ulid/v2 | v2.1.2 | 2026-07-23 | Apache-2.0 | core |
| github.com/opencontainers/go-digest | v1.0.0 | 2020-05-13 | Apache-2.0 | core |
| github.com/pierrec/lz4/v4 | v4.1.34 | 2026-11-21 | BSD-3-Clause | core |
| github.com/pquerna/otp | v1.5.0 | 2024-12-31 | Apache-2.0 | core |
| github.com/redis/go-redis/v9 | v9.24.0 | 2026-11-24 | BSD-2-Clause | core |
| github.com/seiflotfy/cuckoofilter | v0.0.0-20240715131351-a2f2c23f1771 | 2024-07-15 | MIT | core |
| github.com/sergi/go-diff | v1.4.5 | 2026-11-17 | MIT | core |
| github.com/sony/gobreaker/v2 | v2.4.0 | 2026-01-01 | MIT | core |
| github.com/tidwall/wal | v1.2.1 | 2025-08-31 | MIT | core |
| github.com/zhangyunhao116/skipmap | v0.10.1 | 2022-10-24 | MIT | core |
| go.etcd.io/bbolt | v1.5.0 | 2026-06-03 | MIT | core |
| go.uber.org/ratelimit | v0.3.1 | 2024-03-04 | MIT | core |
| golang.org/x/crypto | v0.59.0 | 2026-11-10 | BSD-3-Clause | core |
| golang.org/x/net | v0.63.0 | 2026-11-17 | BSD-3-Clause | core |
| golang.org/x/sync | v0.25.0 | 2026-10-15 | BSD-3-Clause | core |
| golang.org/x/time | v0.16.0 | 2026-08-19 | BSD-3-Clause | core |
| gonum.org/v1/gonum | v0.17.0 | 2025-12-30 | BSD-3-Clause | core |
| github.com/cockroachdb/pebble/v2 | v2.1.7 | 2026-08-24 | BSD-3-Clause | heavy/pebble |
| github.com/blevesearch/bleve/v2 | v2.6.3 | 2026-11-04 | Apache-2.0 | heavy/bleve |
| go.temporal.io/sdk | v1.52.0 | 2026-11-24 | MIT | heavy/temporal |
| go.etcd.io/etcd/client/v3 | v3.7.4 (tag client/v3.7.4) | 2026-11-18 | Apache-2.0 | heavy/etcd |
| github.com/hashicorp/raft | v1.8.0 | 2026-09-16 | MPL-2.0 | heavy/hashicorp |
| github.com/hashicorp/memberlist | v0.7.0 | 2026-09-16 | MPL-2.0 | heavy/hashicorp |
| github.com/openfga/go-sdk | v0.8.4 | 2026-11-12 | Apache-2.0 | heavy/openfga |
| github.com/openbao/openbao/sdk/v2 | v2.7.1 (tag sdk/v2.7.1) | 2026-09-23 | MPL-2.0 | heavy/openbao |

Licence notes: MPL-2.0 (raft, memberlist, OpenBao) is file-level copyleft: modified MPL files must stay MPL; linking from other code is fine. This is a summary, not legal advice. `heavy/openbao` needs Go 1.27 because `openbao/sdk/v2` declares `go 1.27.0`. Security floor: `klauspost/compress` must be at least v1.20.2 for advisory GO-2026-6865 (from the research task's citations; this repository pins v1.20.5).

## Standard-library facts checked in Go 1.24.7 source

The code relies on these; each was read in `/usr/local/go1.24.7/src` during the build. Newer Go versions keep these APIs, but re-check behaviour notes against your toolchain.

| Fact | Where |
|---|---|
| `crypto/rand.Reader` uses getrandom(2) on Linux and ProcessPrng on Windows | `crypto/rand/rand.go:21,25` |
| `rand.Text()` returns at least 128 bits of randomness | `crypto/rand/text.go:11-14` |
| `cipher.NewGCMWithRandomNonce`: random 96-bit nonce; a key must not encrypt more than 2^32 messages | `crypto/cipher/gcm.go:87-93` |
| `tls.X25519MLKEM768` curve ID exists | `crypto/tls/common.go:152` |
| Built-in maps are Swiss tables: groups of 8 slots, 7-bit H2 tags | `internal/runtime/maps/map.go:24-29`, `internal/abi/map_swiss.go:18` |
| `os.OpenRoot` and `(*os.Root).FS` exist; `MkdirAll`/`WriteFile` on Root do not (so `gencat` uses `Mkdir` and `OpenFile`) | `os/root.go:75,246` and its method list |
| `http.FileServerFS`, `(*http.Request).PathValue` | `net/http/fs.go:976`, `net/http/request.go:1469` |
| `slog.NewLogLogger` | `log/slog/logger.go:174` |
| `syscall.SIGTERM` is defined on Windows (labserver's signal handling is portable) | `syscall/types_windows.go:68` |
| sendfile/splice fast paths and why wrappers defeat them | cited inline in `internal/optimisation/zerocopy` |

## Not verified

- Go 1.26 and 1.27 behaviour in general: nothing was run on those versions.
- Go 1.27 additions the research task mentions (a `uuid` package with `NewV7`, `encoding/json/jsontext`): not used, not checked.
- Interaction of `go.work` with the `replace github.com/CalmAfterReboot/bls-algo-lab => ../..` lines in the heavy modules: not built. The Makefile sets `GOWORK=off` and builds each module on its own to avoid depending on it.
- No container image tags are given for test services, because none were checked.

## Sources

The research task run in this conversation retrieved the pages below and cited them in its report; they were not re-opened while the code was written. Per-entry citations are in `catalog/research-sources.json`, each domain README and the lab's Sources tab.

Toolchain:
- https://go.dev/doc/devel/release
- https://go.dev/doc/go1.27
- https://go.dev/doc/go1.26
- https://go.dev/doc/go1.24
- https://pkg.go.dev/crypto/rand
- https://github.com/openrewrite/rewrite/pull/9484 (secondary: klauspost/compress advisory bump)
- Secondary aggregators also cited: hidekazu-konishi.com, stevenpg.com, mungomash.com, golangy.com

Libraries:
- https://pkg.go.dev/gonum.org/v1/gonum/graph
- https://pkg.go.dev/github.com/redis/go-redis/v9
- https://pkg.go.dev/github.com/smallnest/weighted
- https://pkg.go.dev/github.com/openbao/openbao/sdk/v2/helper/shamir
- https://pkg.go.dev/github.com/cockroachdb/pebble/v2
- https://pkg.go.dev/go.etcd.io/etcd/client/v3/concurrency

Code-standards references in [CODE-STANDARDS.md](CODE-STANDARDS.md) were not opened in this session.
