#!/usr/bin/env bash
set -euo pipefail

repo_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
compose_file="$repo_dir/deploy/compose/compose.yml"
api_url=${E2E_API_URL:-http://localhost:8080/api/v1}
tmp_dir=$(mktemp -d)

compose() { docker compose -f "$compose_file" --profile full "$@" >/dev/null; }
api() { curl --fail --silent --show-error "$@"; }
# status_of <curl args...>: HTTP status only, never fails.
status_of() { curl --silent --output "$tmp_dir/body" --write-out '%{http_code}' --max-time 15 "$@" || true; }

restore() {
  compose start redis rabbitmq mock-payment 2>/dev/null || true
  compose up -d worker 2>/dev/null || true
  rm -rf "$tmp_dir"
}
trap restore EXIT

wait_status() {
  local url=$1 expected=$2
  for _ in $(seq 1 30); do
    if [[ $(curl --silent --output /dev/null --write-out '%{http_code}' --max-time 5 "$url" || true) == "$expected" ]]; then
      return 0
    fi
    sleep 1
  done
  echo "timed out waiting for $url status $expected" >&2
  return 1
}

cd "$repo_dir"
make reset >/dev/null

buyer_token=$(api "$api_url/auth/demo-login" \
  -H 'Content-Type: application/json' -d '{"role":"buyer"}' | jq -r .accessToken)
auth_header="Authorization: Bearer $buyer_token"

api -X PUT "$api_url/cart/items/01989f00-0000-7000-8000-000000000401" \
  -H "$auth_header" -H 'Content-Type: application/json' -d '{"quantity":1}' >/dev/null

compose stop rabbitmq
wait_status "$api_url/health/ready" 503
wait_status "$api_url/health/live" 200

purchase=$(api -X POST "$api_url/checkout" \
  -H "$auth_header" -H "Idempotency-Key: outage-rabbit-$(date +%s)")
purchase_id=$(jq -r .id <<<"$purchase")
api -X POST "$api_url/purchases/$purchase_id/pay" \
  -H "$auth_header" -H 'Content-Type: application/json' -d '{"outcome":"succeeded"}' >/dev/null

compose start rabbitmq
compose up -d worker
wait_status "$api_url/health/ready" 200
paid_notification() { api "$api_url/notifications" -H "$auth_header" | jq -e '.items | any(.kind == "purchase.paid")' >/dev/null; }
for _ in $(seq 1 30); do paid_notification && break; sleep 1; done
paid_notification

compose stop redis
wait_status "$api_url/health/ready" 503
api "$api_url/cart" -H "$auth_header" >/dev/null
login_status=$(status_of -X POST "$api_url/auth/demo-login" -H 'Content-Type: application/json' -d '{"role":"buyer"}')
[[ "$login_status" == 503 ]]
compose start redis
wait_status "$api_url/health/ready" 200

api -X PUT "$api_url/cart/items/01989f00-0000-7000-8000-000000000402" \
  -H "$auth_header" -H 'Content-Type: application/json' -d '{"quantity":1}' >/dev/null
stock_before=$(api "$api_url/catalog/products/indigo-utility-tray" | jq '.variants[0].stock')
compose stop mock-payment
checkout_status=$(status_of -X POST "$api_url/checkout" -H "$auth_header" -H "Idempotency-Key: outage-payment-$(date +%s)")
[[ "$checkout_status" == 503 ]]
stock_after=$(api "$api_url/catalog/products/indigo-utility-tray" | jq '.variants[0].stock')
[[ "$stock_before" == "$stock_after" ]]
compose start mock-payment
wait_status http://localhost:8081/health/live 200

echo "outage recovery checks passed"
