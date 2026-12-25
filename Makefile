# BeeProject – build, run and check.
#
#   make build   the web frontend, then the single binary bin/beeproject with it embedded
#   make dev     backend with dev login plus the vite dev server
#   make seed    demo data into an empty BEE_DATA_DIR (three projects, wiki pages, three users); SEED_ARGS=--large
#   make test    Go tests
#   make e2e     end-to-end tests (Playwright, e2e/) against the built binary with dev login and demo data:
#                the gate before a release; not part of `make check`
#   make check   the gate: gofmt, go vet, Go tests, and for the frontend type check, lint,
#                unit tests and build (the frontend steps run once web/package.json exists)
#   make guide   retakes the pictures of the illustrated guide (docs/guide), German and English
#   make licenses  the licence texts of everything that is built in (internal/licenses), after a dependency
#                changed; `make check` fails when they do not fit
#   make clean

GO      ?= $(or $(shell command -v go 2>/dev/null),$(HOME)/.local/go/bin/go)
GOFMT   ?= $(dir $(GO))gofmt
NPM     ?= npm
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

# The frontend lives in web/. Everything here works without it.
HAVE_WEB := $(wildcard web/package.json)

# Ports and data directory of `make dev`; override them to run several checkouts side by side.
BEE_LISTEN   ?= :8080
BEE_DATA_DIR ?= ./data
VITE_PORT    ?= 5173

.PHONY: build web web-deps dev seed test licenses e2e guide check clean

build: web
ifneq ($(HAVE_WEB),)
	$(GO) build -trimpath -tags webembed -ldflags "$(LDFLAGS)" -o bin/beeproject ./cmd/beeproject
else
	@echo "web/package.json not found: building without the frontend (placeholder page)"
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/beeproject ./cmd/beeproject
endif

web-deps:
ifneq ($(HAVE_WEB),)
	@if [ ! -d web/node_modules ] || [ web/package-lock.json -nt web/node_modules ]; then \
		if [ -f web/package-lock.json ]; then $(NPM) --prefix web ci; else $(NPM) --prefix web install; fi; \
		touch web/node_modules; \
	fi
endif

web: web-deps
ifneq ($(HAVE_WEB),)
	$(NPM) --prefix web run build
endif

# Backend on BEE_LISTEN with the dev login, vite on VITE_PORT proxying /api and /auth to it.
dev: web-deps
ifneq ($(HAVE_WEB),)
	@trap 'kill 0' INT TERM EXIT; \
	BEE_DEV_AUTH=true BEE_LISTEN=$(BEE_LISTEN) BEE_DATA_DIR=$(BEE_DATA_DIR) \
	BEE_BASE_URL=http://localhost:$(VITE_PORT) $(GO) run ./cmd/beeproject & \
	BEE_BACKEND=http://localhost$(BEE_LISTEN) $(NPM) --prefix web run dev -- --port $(VITE_PORT) --strictPort & \
	wait
else
	BEE_DEV_AUTH=true BEE_LISTEN=$(BEE_LISTEN) BEE_DATA_DIR=$(BEE_DATA_DIR) $(GO) run ./cmd/beeproject
endif

# Demo data for development (internal/seed). Refuses when the database already has projects.
seed:
	BEE_DATA_DIR=$(BEE_DATA_DIR) $(GO) run ./cmd/beeproject seed $(SEED_ARGS)

test:
	$(GO) test ./...

# Needs the frontend build: it says which npm packages are in the bundle. $(GO) goes first in the PATH for the
# program's own calls of `go`.
LICENSES := PATH="$(dir $(GO)):$$PATH" $(GO) run ./internal/licenses/generate
licenses: web
	$(LICENSES)

# End-to-end tests: builds the binary, starts it on E2E_PORT (default 18082) with a fresh data directory
# seeded by `beeproject seed`, and drives it with Chromium. E2E_ARGS goes to playwright (e.g. --headed, -g wiki);
# E2E_BROWSER=firefox, webkit or all runs the suite in the other browsers.
E2E_BROWSER ?= chromium
E2E_BROWSERS := $(if $(filter all,$(E2E_BROWSER)),chromium firefox webkit,$(E2E_BROWSER))
e2e: build
	@if [ ! -d e2e/node_modules ] || [ e2e/package-lock.json -nt e2e/node_modules ]; then \
		$(NPM) --prefix e2e ci && touch e2e/node_modules; fi
	cd e2e && npx playwright install $(E2E_BROWSERS) && npx playwright test $(foreach b,$(E2E_BROWSERS),--project=$(b)) $(E2E_ARGS)

# The pictures of docs/guide: the real binary with demo data of their own, drawn on by e2e/guide.
# GUIDE_DONE is a command for afterwards, if a checkout has one.
guide: build
	@if [ ! -d e2e/node_modules ]; then $(NPM) --prefix e2e ci; fi
	cd e2e && npx playwright install chromium && node guide/make.mjs
	@$(GUIDE_DONE)

check: web-deps
	@unformatted=$$($(GOFMT) -l cmd internal web/*.go); if [ -n "$$unformatted" ]; then \
		echo "not gofmt-formatted:"; echo "$$unformatted"; exit 1; fi
	$(GO) vet ./...
	$(GO) test -race ./...
ifneq ($(HAVE_WEB),)
	$(NPM) --prefix web run check
	$(NPM) --prefix web run lint
	$(NPM) --prefix web run test
	$(NPM) --prefix web run build
	$(LICENSES) -check
	$(GO) vet -tags webembed ./web/ ./cmd/...
	$(GO) build -trimpath -tags webembed -ldflags "$(LDFLAGS)" -o bin/beeproject ./cmd/beeproject
endif
	@echo "check: ok"

clean:
	rm -rf bin web/build web/.svelte-kit e2e/test-results e2e/playwright-report

# Further rules of a checkout, if it has any (*.mk beside this file).
-include $(wildcard *.mk)
