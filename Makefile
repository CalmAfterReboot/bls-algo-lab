# SysAlgo make targets. Nothing here touches anything outside this directory
# except the Go module and build caches. Risk tier per target:
#   verify, heavy-verify, vuln, fuzz   READ-ONLY (builds and tests; writes caches)
#   tidy                               REVERSIBLE: rewrites go.mod/go.sum (git diff to review, git checkout to undo); downloads modules
#   lab                                REVERSIBLE: rewrites generated docs and lab/index.html
#   labserver                          REVERSIBLE: runs a demo server on 127.0.0.1:8080 until Ctrl-C (lab use only)

GO     ?= go
HEAVY  := heavy/bleve heavy/etcd heavy/hashicorp heavy/openbao heavy/openfga heavy/pebble heavy/temporal
FUZZTIME ?= 30s
export GOWORK := off

.PHONY: help tidy verify heavy-verify vuln fuzz lab labserver

help:
	@echo "make tidy | verify | heavy-verify | vuln | fuzz | lab | labserver"

## Fetch modules and write go.sum for the core and every heavy module.
## The go command checks each download against sum.golang.org.
tidy:
	$(GO) mod tidy
	@for d in $(HEAVY); do echo "== $$d"; (cd $$d && $(GO) mod tidy) || exit 1; done

## gofmt, vet (default and adapters builds), race tests, generated files current.
verify:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	$(GO) vet ./...
	$(GO) vet -tags adapters ./...
	$(GO) test -race -count=1 ./...
	$(GO) run ./tools/gencat -check

## The heavy sub-modules (Pebble, Bleve, Temporal, etcd, HashiCorp, OpenFGA, OpenBao).
## The etcd test runs only when ETCD_ENDPOINTS points at a disposable lab etcd.
heavy-verify:
	@for d in $(HEAVY); do echo "== $$d"; (cd $$d && $(GO) vet ./... && $(GO) test -race -count=1 ./...) || exit 1; done

## Needs govulncheck: go install golang.org/x/vuln/cmd/govulncheck@latest
vuln:
	govulncheck ./...
	@for d in $(HEAVY); do echo "== $$d"; (cd $$d && govulncheck ./...) || exit 1; done

## Run every fuzz target for FUZZTIME each.
fuzz:
	@for pkg in $$(grep -rl --include='*_test.go' '^func Fuzz' internal | xargs -n1 dirname | sort -u); do \
	  for f in $$(grep -ho '^func Fuzz[A-Za-z0-9_]*' $$pkg/*_test.go | cut -d' ' -f2); do \
	    echo "== $$pkg $$f"; $(GO) test -run=NONE -fuzz="^$$f$$" -fuzztime=$(FUZZTIME) ./$$pkg || exit 1; \
	  done; done

## Regenerate internal/*/README.md, docs/CATALOG.md, docs/ADAPTERS.md, lab/index.html.
lab:
	$(GO) run ./tools/gencat

## Library-backed wiring. Needs LAB_WEBHOOK_SECRET (32+ bytes), e.g. from: openssl rand -hex 32
labserver:
	$(GO) run -tags adapters ./cmd/labserver -lab ./lab

## Assemble the deployable site in public/: story page at /lab/, offline lab at /lab/app/, the
## Go->WASM playground and the members-area placeholder.
## REVERSIBLE: overwrites files in public/ and never deletes (CI starts from a clean checkout).
GOROOT_DIR = $(shell $(GO) env GOROOT)
site: lab
	mkdir -p public/lab/app
	cp web/index.html public/lab/index.html
	cp lab/index.html public/lab/app/index.html
	cp -r web/static/. public/
	GOOS=js GOARCH=wasm $(GO) build -trimpath -ldflags="-s -w" -o public/lab/lab.wasm ./cmd/wasmlab
	cp $(GOROOT_DIR)/lib/wasm/wasm_exec.js public/lab/wasm_exec.js

.PHONY: site
