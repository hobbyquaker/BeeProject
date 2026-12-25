#!/bin/sh
# Starts the BeeProject binary for the end-to-end tests: a fresh data directory with the demo data
# of `beeproject seed`, the dev login on, on E2E_PORT. Called by playwright.config.ts.
set -eu
cd "$(dirname "$0")/.."
BIN=${E2E_BIN:-./bin/beeproject}
PORT=${E2E_PORT:-18082}
DATA=${E2E_DATA_DIR:-$(mktemp -d "${TMPDIR:-/tmp}/beeproject-e2e.XXXXXX")}
if [ ! -x "$BIN" ]; then
	echo "e2e: $BIN not found; run 'make build' first (make e2e does)" >&2
	exit 1
fi
rm -rf "$DATA"
mkdir -p "$DATA"
trap 'rm -rf "$DATA"' EXIT
export BEE_DATA_DIR="$DATA" BEE_DEV_AUTH=true BEE_LISTEN="127.0.0.1:$PORT" BEE_BASE_URL="http://127.0.0.1:$PORT"
# The assistant (assistant.spec.ts): Olga is the admin, and a scripted model stands in for a provider.
export BEE_ADMINS=olga@example.org BEE_DEV_FAKE_LLM=true
# The push service of push.spec.ts, which the test runs itself.
export BEE_DEV_PUSH_ORIGIN="http://127.0.0.1:$((PORT + 1000))"
unset BEE_OIDC_ISSUER BEE_OIDC_CLIENT_ID BEE_OIDC_CLIENT_SECRET BEE_WIKI_REMOTE_URL
"$BIN" seed >/dev/null
# The request log goes to a file: it helps after a failure and is noise otherwise.
mkdir -p e2e/test-results
"$BIN" 2>e2e/test-results/server.log &
pid=$!
trap 'kill "$pid" 2>/dev/null; wait "$pid" 2>/dev/null; rm -rf "$DATA"' EXIT INT TERM
wait "$pid"
