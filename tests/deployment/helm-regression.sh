#!/bin/sh
set -eu

chart=deploy/helm
values=$chart/values-local.yaml
k3s=$chart/values-k3s.yaml
work_dir=$(mktemp -d)
trap 'rm -rf "$work_dir"' EXIT HUP INT TERM

fail() {
  echo "$1" >&2
  exit 1
}

# render <name> <values file> [helm args...]: writes $work_dir/<name>.yaml
render() {
  name=$1 file=$2
  shift 2
  helm template cartlabs "$chart" --namespace cartlabs --values "$file" "$@" >"$work_dir/$name.yaml"
}

render networkpolicy "$values" --show-only templates/networkpolicy.yaml
render search-jobs "$values" --show-only templates/search-jobs.yaml
render observability "$values" --set observability.enabled=true --show-only templates/observability.yaml
render k3s-deployments "$k3s" --show-only templates/deployments.yaml
render full-services "$k3s" --show-only templates/services.yaml
render full-ingress "$k3s" --show-only templates/ingress.yaml
render full-smoke "$k3s" --show-only templates/tests/smoke-test.yaml
render backend-deployments "$k3s" --set web.enabled=false --set-string ingress.target=api --show-only templates/deployments.yaml
render backend-services "$k3s" --set web.enabled=false --set-string ingress.target=api --show-only templates/services.yaml
render backend-ingress "$k3s" --set web.enabled=false --set-string ingress.target=api --show-only templates/ingress.yaml
render backend-smoke "$k3s" --set web.enabled=false --set-string ingress.target=api --show-only templates/tests/smoke-test.yaml
render helm-hooks "$k3s"
render argocd-hooks "$k3s" --set-string hooks.mode=argocd

if helm lint "$chart" --values "$values" \
  --set-string observability.traceSampleRatio=0 >"$work_dir/zero-trace-ratio.log" 2>&1; then
  fail 'trace sampling ratio must reject zero'
fi

if helm lint "$chart" --values "$k3s" \
  --set web.enabled=false >"$work_dir/invalid-topology.log" 2>&1; then
  fail 'web-disabled topology must require API ingress target'
fi

if grep -q 'namespaceSelector:' "$work_dir/networkpolicy.yaml"; then
  fail 'network policies must use release pod selectors for same-namespace traffic'
fi

selector_count=$(grep -c 'app.kubernetes.io/instance: cartlabs' "$work_dir/networkpolicy.yaml")
if [ "$selector_count" -lt 8 ]; then
  fail 'dependency policies do not select both target and allowed release pods'
fi

wait_count=$(grep -c 'name: wait-postgresql' "$work_dir/search-jobs.yaml")
if [ "$wait_count" -ne 2 ] || ! grep -q 'pg_isready.*SEARCH_DATABASE_URL' "$work_dir/search-jobs.yaml"; then
  fail 'search hooks must wait for their PostgreSQL database'
fi

if ! grep -A5 'startupProbe:' "$work_dir/observability.yaml" | grep -q 'failureThreshold: 30'; then
  fail 'Tempo startup probe grace missing'
fi

if ! grep -q 'name: COOKIE_SECURE' "$work_dir/k3s-deployments.yaml" || \
    ! grep -A1 'name: COOKIE_SECURE' "$work_dir/k3s-deployments.yaml" | grep -q 'value: "true"'; then
  fail 'external HTTPS must enable secure cookies independently of origin TLS'
fi

if ! grep -A1 'name: DEMO_MODE' "$work_dir/k3s-deployments.yaml" | grep -q 'value: "true"'; then
  fail 'web deployment must receive demo mode'
fi

for full_manifest in "$work_dir/k3s-deployments.yaml" "$work_dir/full-services.yaml"; do
  if ! grep -q 'name: cartlabs-web' "$full_manifest"; then
    fail 'full mode must include web Deployment and Service'
  fi
done
if ! grep -A1 'name: cartlabs-web' "$work_dir/full-ingress.yaml" | grep -q 'number: 3000'; then
  fail 'full mode ingress must route to web port 3000'
fi
if ! grep -q 'cartlabs-web:3000' "$work_dir/full-smoke.yaml"; then
  fail 'full mode smoke test must check web'
fi

for backend_manifest in "$work_dir/backend-deployments.yaml" "$work_dir/backend-services.yaml"; do
  if grep -q 'name: cartlabs-web' "$backend_manifest"; then
    fail 'backend mode must omit web Deployment and Service'
  fi
done
for component in api worker search mock-payment; do
  if ! grep -q "name: cartlabs-$component" "$work_dir/backend-deployments.yaml"; then
    fail "backend mode must retain $component Deployment"
  fi
done
if ! grep -A1 'name: cartlabs-api' "$work_dir/backend-ingress.yaml" | grep -q 'number: 8080'; then
  fail 'backend mode ingress must route to API port 8080'
fi
if grep -q 'cartlabs-web:3000' "$work_dir/backend-smoke.yaml"; then
  fail 'backend mode smoke test must omit web check'
fi
if ! grep -q 'cartlabs-api:8080/api/v1/health/ready' "$work_dir/backend-smoke.yaml"; then
  fail 'backend mode smoke test must retain API check'
fi

# Argo CD cannot tell install from upgrade: Helm hooks must not leak into argocd mode.
if grep -q 'helm.sh/hook' "$work_dir/argocd-hooks.yaml"; then
  fail 'argocd hook mode must not render Helm hooks'
fi
if grep -q 'name: cartlabs-seed' "$work_dir/argocd-hooks.yaml"; then
  fail 'argocd hook mode must omit install-only seed Job'
fi
argo_hook() {
  awk -v name="$1" '
    /^---/ { doc = "" }
    { doc = doc $0 "\n" }
    /^  name: / && $2 == name { found = 1 }
    found && /^spec:/ { print doc; exit }
  ' "$work_dir/argocd-hooks.yaml"
}
for expected in 'cartlabs-migrate:Sync:"0"' 'cartlabs-search-migrate:Sync:"0"' \
    'cartlabs-search-reindex:PostSync:"0"' 'cartlabs-smoke:PostSync:"1"'; do
  name=${expected%%:*}; rest=${expected#*:}; phase=${rest%%:*}; wave=${rest#*:}
  doc=$(argo_hook "$name")
  if ! printf '%s' "$doc" | grep -q "argocd.argoproj.io/hook: $phase" || \
      ! printf '%s' "$doc" | grep -q "argocd.argoproj.io/sync-wave: $wave"; then
    fail "$name must be Argo CD $phase hook in wave $wave"
  fi
done
if [ "$(grep -A4 '^kind: StatefulSet' "$work_dir/argocd-hooks.yaml" | grep -c 'sync-wave: "-1"')" -ne 2 ]; then
  fail 'data StatefulSets must sync in wave -1 before migrations'
fi
for hook in 'post-install,pre-upgrade' 'post-install,post-upgrade' 'post-install' 'test'; do
  if ! grep -q "helm.sh/hook: $hook\$" "$work_dir/helm-hooks.yaml"; then
    fail "helm hook mode must keep $hook hook"
  fi
done

grafana_public=$(helm template cartlabs "$chart" --namespace cartlabs --values "$k3s" \
  --set-string observability.grafana.host=grafana.example.test --show-only templates/observability.yaml)
if ! printf '%s' "$grafana_public" | grep -q 'host: "grafana.example.test"' || \
    ! printf '%s' "$grafana_public" | grep -q 'GF_SERVER_ROOT_URL, value: "https://grafana.example.test/"'; then
  fail 'grafana host must render Ingress and external root URL'
fi
if grep -q 'GF_SERVER_ROOT_URL' "$work_dir/helm-hooks.yaml" || \
    grep -q 'name: cartlabs-grafana$' -A0 "$work_dir/full-ingress.yaml"; then
  fail 'grafana must stay internal without host'
fi

echo 'Helm behavior regression checks passed.'
