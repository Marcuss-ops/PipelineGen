# make/build.mk - thematic include (P2 Manutenibilita, July 2026).
#
# Per AGENTS.md max_lines_per_file: 1000 plus the P2 directive,
# the canonical build chain is split into 7 thematic includes.
# This file holds only the build-bucket targets. Cross-bucket
# dependencies (e.g. a -live target -> auth-check) resolve
# naturally via Make's recursive target resolution.
# Root Makefile contains include make/*.mk plus all: build.

#   verify-<area>          Registered component checks (HEADLESS, part of verify-main/full)
#   verify-<area>-live     Operational battery for the area (BROWSER+DRIVE,
#                          NOT part of verify-main — run only post-deploy)
# Examples: verify-images (Go tests) vs verify-images-live (images_e2e.sh battery).
# Mixing the two surfaces in a single target is forbidden: keep the headless
# Use: make build VERSION=1.2.0
VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo "dev")
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
# Build identity (platform/buildinfo): the stamps must point at symbols that
# EXIST. The previous `-X main.buildVersion=... -X main.commitHash=...` named
# variables no Go file declared, so the linker dropped them silently and every
# binary shipped with no embedded identity at all — which is why answering
# "is this the binary I just built?" required auditing systemd units, `ps`,
# port owners and binary mtimes by hand.
BUILDINFO_PKG := github.com/Marcuss-ops/PipelineGen/internal/platform/buildinfo
BUILD_TIME   := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
BUILD_GIT_DIRTY := $(shell if [ -n "$$(git -C $(CURDIR) status --porcelain --untracked-files=normal 2>/dev/null)" ]; then printf true; else printf false; fi)
LDFLAGS  = -X $(BUILDINFO_PKG).Version=$(VERSION) -X $(BUILDINFO_PKG).GitCommit=$(COMMIT) -X $(BUILDINFO_PKG).BuildTime=$(BUILD_TIME) -X $(BUILDINFO_PKG).GitDirtyOverride=$(BUILD_GIT_DIRTY)

# Go binary (overridable from the environment).
# Use: make build GO=/opt/go-1.25/bin/go
GO ?= go

# Fast local/CI defaults. They remain overridable for constrained workers:
# `make GO_PARALLEL=8` or `make GOFLAGS_EXTRA=...`.
GO_PARALLEL ?= 20
GOFLAGS_EXTRA ?=
GO_BUILD_GOFLAGS ?= -p=$(GO_PARALLEL) $(GOFLAGS_EXTRA)
GO_LINKER ?= mold
GO_LINKER_FLAGS := $(shell if command -v $(GO_LINKER) >/dev/null 2>&1; then printf '%s' '-linkmode external -extldflags -fuse-ld=$(GO_LINKER)'; fi)

# Rust execution plane: BrainRust owns the toolchain, ICU linkage, tests and
# release artifacts. PipelineGen consumes only checksum-verified binaries.
# The release, its published commit and the ICU ABI major are read from the
# tracked pin (architecture/releases.json), never restated here: the stale
# Dockerfile default v0.3.0 and the v0.3.8 Makefile default used to disagree.
# The pin is the release ABI, not pkg-config's development-header major;
# rust-fetch separately checks the runtime sonames.
RELEASE_PIN ?= architecture/releases.json
RELEASE_PIN_READER ?= scripts/ci/release_pin.py
BRAINRUST_VERSION ?= $(shell python3 $(RELEASE_PIN_READER) brainrust.version $(RELEASE_PIN))
RUST_FETCH_BASE_URL ?= https://github.com/Marcuss-ops/BrainRust/releases/download
# Optional checksum-verified local copy of the same release assets (offline/CI
# cache). v0.3.8 adds multilingual overlay planning, relative dates, spoken
# number words, persistent semantic caching and the `preflight` operation.
# v0.3.0 was the first bundle carrying the mediaexec.v2 cut-checksum contract.
RUST_ARTIFACTS_DIR ?=
RUST_BIN_DIR ?= $(CURDIR)/bin
ICU_MAJOR ?= $(shell python3 $(RELEASE_PIN_READER) brainrust.icu_major $(RELEASE_PIN))

# Canonical token-file SSOT (AGENTS.md "Authentication SSOT (Velox admin token)").
# Agents normally load via scripts/with-velox-auth; exporting TOKEN_FILE here is a
# belt-and-braces bootstrap so any Make recipe that needs VELOX_ADMIN_TOKEN can
# source it from the canonical file without re-running the wrapper. The
# variables VELOX_ADMIN_TOKEN / VELOX_WORKER_TOKEN / VELOX_PORT are the only
# tokens this project reads; placeholders (e.g. test-admin-token-12345) are
# forbidden — see AGENTS.md.
TOKEN_FILE ?= /etc/pipelinegen/pipelinegen.env
export TOKEN_FILE

go-version-guard: go-version-check

go-version-check:
	@REQ=$$(awk '/^go [0-9]/ {print $$2}' go.mod); \
	TOOLCHAIN=$$(awk '/^toolchain go[0-9]/ {sub(/^toolchain go/, ""); print}' go.mod); \
	REQ_EFFECTIVE=$${TOOLCHAIN:-$$REQ}; \
	HOST=$$($(GO) version | awk '{print $$3}' | sed 's/^go//'); \
	REQ_MIN=$$(echo "$$REQ_EFFECTIVE" | awk -F. '{print $$1"."$$2}'); \
	HOST_MIN=$$(echo "$$HOST" | awk -F. '{print $$1"."$$2}'); \
	if [ "$$HOST_MIN" != "$$REQ_MIN" ]; then \
	    echo "❌ Go version mismatch: go.mod requires Go $$REQ_EFFECTIVE ($$REQ_MIN.x), host has $$HOST"; \
	    echo "Remediation options:"; \
	    echo "  1. Re-run with: make build GO=/path/to/required-go (or set GO in your shell rc)"; \
	    echo "  2. Install the required toolchain: go install golang.org/dl/go$$REQ_EFFECTIVE@latest && go$$REQ_EFFECTIVE download"; \
	    echo "  3. Update the 'go'/'toolchain' directive in go.mod if the requirement changed"; \
	    exit 1; \
	elif [ "$$(printf '%s\n%s\n' "$$REQ_EFFECTIVE" "$$HOST" | sort -V | head -n1)" != "$$REQ_EFFECTIVE" ]; then \
	    echo "❌ Go patch mismatch: go.mod requires $$REQ_EFFECTIVE, host has $$HOST"; \
	    echo "   Install the required toolchain or run with GOTOOLCHAIN=auto"; \
	    exit 1; \
	else \
	    echo "✅ Go version $$HOST meets requirement $$REQ_EFFECTIVE"; \
	fi

# Web Admin removed 2026-08-25 — no embedded frontend remains.

# Build the entry-point binaries. Outputs land in ./bin/ to keep the project
# root clean (see `make clean`).
#
# Three canonical binaries (Operational Readiness PR, June 2026):
#   - bin/pipelinegen : HTTP server (cmd/server) — runs by default with
#                       `--mode all` so a single boot covers HTTP +
#                       worker + scheduler + maintenance sweepers.
#   - bin/admin       : one-shot CLI (cmd/admin) — subcommands include
#                       gen-api-docs, db, etc.
#   - bin/worker      : cross-host worker (cmd/worker) — registers
#                       against an HTTP broker via VELOX_BROKER_URL for
#                       users running the long-running worker on a
#
# Install the pinned BrainRust release: 4 binaries, 6 names in bin/.
# ICU_MAJOR is the pinned release ABI. RUST_ARTIFACTS_DIR may point at a local
# copy of the release assets for offline installs; it is still a release bundle,
# not source.
rust-fetch:
	@test -n "$(ICU_MAJOR)" || (echo "BrainRust ICU ABI pin is missing from $(RELEASE_PIN) (make verify-release-pin)" >&2; exit 1)
	@BRAINRUST_VERSION="$(BRAINRUST_VERSION)" \
	 RUST_FETCH_BASE_URL="$(RUST_FETCH_BASE_URL)" \
	 RUST_ARTIFACTS_DIR="$(RUST_ARTIFACTS_DIR)" \
	 RUST_ICU_MAJOR="$(ICU_MAJOR)" \
	 RUST_BIN_DIR="$(RUST_BIN_DIR)" \
	 bash scripts/ci/rust-fetch.sh

build: go-version-check rust-fetch
	@mkdir -p bin
	GOFLAGS="$(GO_BUILD_GOFLAGS)" $(GO) build -ldflags "$(LDFLAGS) $(GO_LINKER_FLAGS)" -v -o bin/pipelinegen      ./cmd/server
	GOFLAGS="$(GO_BUILD_GOFLAGS)" $(GO) build -ldflags "$(LDFLAGS) $(GO_LINKER_FLAGS)" -v -o bin/admin            ./cmd/admin
	GOFLAGS="$(GO_BUILD_GOFLAGS)" $(GO) build -ldflags "$(LDFLAGS) $(GO_LINKER_FLAGS)" -v -o bin/worker           ./cmd/worker
	GOFLAGS="$(GO_BUILD_GOFLAGS)" $(GO) build -ldflags "$(LDFLAGS) $(GO_LINKER_FLAGS)" -v -o bin/velox            ./cmd/velox

# Rebuild media_assets.search_text for specific assets from their CURRENT READY
# transcript tracks and enqueue the canonical asset.index.requested event.
#
# This is the repair path for an asset whose source transcript is quarantined
# (is_current = 0): text-tracks-backfill cannot materialize it, so the
# materializer never reaches its search-text rebuild step and the retired text
# would stay in the column and in the pgvector embedding. The composer is the
# same pgmedia.SearchTextRebuilder the materializer uses.
#
# Dry run by default (current length + current transcript count per asset);
# APPLY=1 rewrites the column and enqueues the reindex. The recipe loads the
# media PostgreSQL environment through scripts/with-velox-media-env.
# Usage: make rebuild-search-text ASSET_IDS=yt_a,yt_b [APPLY=1]
ASSET_IDS ?=
APPLY ?= 0
rebuild-search-text: go-version-check
	@test -n "$(ASSET_IDS)" || (echo "usage: make rebuild-search-text ASSET_IDS=yt_a,yt_b [APPLY=1]" >&2; exit 1)
	@mkdir -p bin
	GOFLAGS="$(GO_BUILD_GOFLAGS)" $(GO) build -o bin/rebuild_search_text ./scripts/ops/rebuild_search_text
	@if [ "$(APPLY)" = "1" ]; then \
	  scripts/with-velox-media-env bin/rebuild_search_text --asset-ids "$(ASSET_IDS)" --apply; \
	else \
	  scripts/with-velox-media-env bin/rebuild_search_text --asset-ids "$(ASSET_IDS)"; \
	fi

# Fail closed when a release build starts from a dirty tree. The live drift
# incident of 2026-11-23 was caused by a build from a modified worktree; the
# gate belongs before rust-fetch so a dirty tree fails before downloading or
# compiling anything. See scripts/ci/check-clean-tree.sh.
check-clean-tree:
	@bash scripts/ci/check-clean-tree.sh

# Build only the server binary. This is the canonical target for server
# smoke checks and lightweight container builds. It is a release path, so it
# requires a clean tree: a dirty binary cannot be attributed to a revision.
# Operator CLIs (admin, velox). Built from the SAME revision as the server:
# a stale bin/admin diagnoses against a contract the running server no longer
# has (ticket 16, P2-8).
build-tools: check-clean-tree go-version-check
	@mkdir -p bin
	GOFLAGS="$(GO_BUILD_GOFLAGS)" $(GO) build -ldflags "$(LDFLAGS) $(GO_LINKER_FLAGS)" -o bin/admin ./cmd/admin
	GOFLAGS="$(GO_BUILD_GOFLAGS)" $(GO) build -ldflags "$(LDFLAGS) $(GO_LINKER_FLAGS)" -o bin/velox ./cmd/velox

build-server: check-clean-tree go-version-check rust-fetch
	@mkdir -p bin
	@set -eu; tmp=bin/pipelinegen.new; trap 'rm -f "$$tmp"' EXIT; \
	  GOFLAGS="$(GO_BUILD_GOFLAGS)" $(GO) build -buildvcs=false -ldflags "$(LDFLAGS) $(GO_LINKER_FLAGS)" -v -o "$$tmp" ./cmd/server; \
	  chmod 0755 "$$tmp"; mv -f "$$tmp" bin/pipelinegen; trap - EXIT

# Build the server binary from an EXPLICIT committed revision in a throwaway
# clean worktree, then install it at OUT (default bin/pipelinegen).
#
# This is the supported alternative to hand-creating a worktree when the
# current tree has uncommitted work: the clean-tree gate still runs, but inside
# a checkout of the named revision, so the artifact is attributable. Use the
# plain `build-server` target when building HEAD from a clean tree.
# Usage: make build-server-sha SHA=<sha-or-tag> [OUT=/path/to/pipelinegen]
SHA ?=
build-server-sha:
	@test -n "$(SHA)" || { echo "usage: make build-server-sha SHA=<sha-or-tag> [OUT=path]" >&2; exit 2; }
	@bash scripts/ci/build-server-from-sha.sh "$(SHA)" "$(if $(OUT),$(OUT),$(CURDIR)/bin/pipelinegen)"

# Build semantic-engine from the BrainRust worktree, not from the pinned
# release, and stamp bin/BRAINRUST_RELEASE.json + bin/.rust-release with the
# exact git_sha so a Go test can never silently run an older planner.
build-rust-local:
	@bash scripts/ci/build-semantic-engine.sh

# Fail when the installed semantic-engine cannot be attributed to the current
# BrainRust HEAD or when a Rust source is newer than the binary. Read-only: no
# cargo/toolchain required.
verify-rust-binary:
	@bash scripts/ci/build-semantic-engine.sh --check

# Run Go unit tests (Go is the canonical test surface; tests here run
# for every `make test` invocation and in CI without requiring Node).
clean:
	rm -rf bin/
	rm -f server admin pipelinegen worker
	rm -f server.exe admin.exe pipelinegen.exe worker.exe
	rm -f *.test.exe
	rm -f nul
	rm -f *.bak
	rm -f coverage.out coverage.html
	rm -rf tmp/

# Rebuild: clean + build in one shot.
# Use after switching branches, pulling new code, or whenever the prior
# build output is suspected to be stale. Idempotent and reproducible:
# `make rebuild` is exactly equivalent to `make clean && make build`,
rebuild: clean build
	@echo "Rebuild complete: ./bin/admin and ./bin/worker"

# Run the server (HTTP + scheduler + maintenance in-process via --mode all).
# Port is read from $VELOX_PORT (canonical default 8000); see
# internal/platform/config/types.go `Server.Port` for the in-tree
run: build
	./bin/pipelinegen --mode all

# Run system doctor check. Port override via VELOX_PORT, same as the doctor target.
# Admin token is read from $VELOX_ADMIN_TOKEN (canonical SSOT). The forbidden
# legacy `ADMIN_TOKEN ?= test-admin-token-12345` placeholder has been removed;
dev:
	air
