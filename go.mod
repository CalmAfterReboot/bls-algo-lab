module github.com/CalmAfterReboot/bls-algo-lab

// go 1.26.0 keeps the module buildable on both supported Go lines (1.26, 1.27).
// toolchain go1.27.5 is the latest patch at time of writing; 1.27.0-1.27.1 carry
// fixed security issues (see docs/VERIFICATION.md).
go 1.26.0

toolchain go1.27.5

// Small, vetted libraries used ONLY by packages under */adapters/*. Every
// algorithm package itself is stdlib-only. Versions are the newest tags read
// from each upstream repository on 2026-11-25 (docs/VERIFICATION.md).
// go.sum is deliberately not shipped: run `make tidy` so the go command fetches
// these from the module proxy and verifies them against sum.golang.org.
require (
	github.com/HdrHistogram/hdrhistogram-go v1.4.0
	github.com/Masterminds/semver/v3 v3.5.0
	github.com/RoaringBitmap/roaring/v2 v2.30.0
	github.com/aclements/go-moremath v0.0.0-20241023150245-c8bbc672ef66
	github.com/agnivade/levenshtein v1.2.2
	github.com/andybalholm/brotli v1.3.0
	github.com/axiomhq/hyperloglog v0.3.0
	github.com/bits-and-blooms/bloom/v3 v3.7.2
	github.com/buraksezer/consistent v1.1.0
	github.com/cenkalti/backoff/v7 v7.0.3
	github.com/cespare/xxhash/v2 v2.3.0
	github.com/cloudflare/ahocorasick v0.0.0-20240916140611-054963ec9396
	github.com/gaissmai/bart v0.30.0
	github.com/klauspost/compress v1.20.5 // security floor v1.20.2 (GO-2026-6865)
	github.com/klauspost/reedsolomon v1.14.2
	github.com/maypok86/otter/v2 v2.4.0
	github.com/oklog/ulid/v2 v2.1.2
	github.com/opencontainers/go-digest v1.0.0
	github.com/pierrec/lz4/v4 v4.1.34
	github.com/pquerna/otp v1.5.0
	github.com/redis/go-redis/v9 v9.24.0
	github.com/seiflotfy/cuckoofilter v0.0.0-20240715131351-a2f2c23f1771
	github.com/sergi/go-diff v1.4.5
	github.com/sony/gobreaker/v2 v2.4.0
	github.com/tidwall/wal v1.2.1
	github.com/zhangyunhao116/skipmap v0.10.1
	go.etcd.io/bbolt v1.5.0
	go.uber.org/ratelimit v0.3.1
	golang.org/x/crypto v0.59.0
	golang.org/x/net v0.63.0
	golang.org/x/sync v0.25.0
	golang.org/x/time v0.16.0
	gonum.org/v1/gonum v0.17.0
)

require (
	github.com/benbjohnson/clock v1.3.0 // indirect
	github.com/bits-and-blooms/bitset v1.24.4 // indirect
	github.com/boombuler/barcode v1.0.1-0.20190219062509-6c824513bacc // indirect
	github.com/dgryski/go-metro v0.0.0-20250106013310-edb8663e5e33 // indirect
	github.com/kamstrup/intmap v0.5.2 // indirect
	github.com/klauspost/cpuid/v2 v2.4.0 // indirect
	github.com/mschoch/smat v0.2.0 // indirect
	github.com/tidwall/gjson v1.10.2 // indirect
	github.com/tidwall/match v1.1.1 // indirect
	github.com/tidwall/pretty v1.2.0 // indirect
	github.com/tidwall/tinylru v1.1.0 // indirect
	github.com/zhangyunhao116/fastrand v0.3.0 // indirect
	go.uber.org/atomic v1.12.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)
