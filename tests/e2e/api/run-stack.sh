#!/usr/bin/env bash
# Build and start worker, mock-payment and API against the Compose
# infrastructure, wait for readiness, then run the Hurl workflow suite.
set -euo pipefail

bin="${RUNNER_TEMP:-$(mktemp -d)}"
pids=()
trap 'kill "${pids[@]}" 2>/dev/null || true' EXIT

start() { # name readiness-url [env...]
  local name=$1 url=$2
  shift 2
  go build -o "$bin/cartlabs-$name" "./apps/$name"
  env "$@" "$bin/cartlabs-$name" >"$bin/cartlabs-$name.log" 2>&1 &
  pids+=($!)
  curl --fail --silent --show-error --retry 30 --retry-all-errors --retry-delay 1 \
    "$url" >/dev/null
}

start worker http://localhost:9091/metrics
start mock-payment http://localhost:8081/health/live
start api http://localhost:8080/api/v1/health/ready DEMO_MODE=true

make e2e-api
