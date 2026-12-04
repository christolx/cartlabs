#!/bin/sh
set -eu

work_dir=$(mktemp -d)
trap 'rm -rf "$work_dir"' EXIT HUP INT TERM
mkdir -p "$work_dir/bin" "$work_dir/state"

cat > "$work_dir/bin/kubectl" <<'EOF'
#!/bin/sh
set -eu
[ "$1" = -n ] && shift 2
args=$*
paused_file=$FAKE_KUBECTL_LOG.paused
case "$args" in
  "get application.argoproj.io/cartlabs")
    [ "${FAKE_NO_ARGOCD:-0}" != 1 ]
    ;;
  "get application.argoproj.io/cartlabs -o jsonpath="*)
    [ "${FAKE_NO_ARGOCD:-0}" != 1 ] || exit 1
    [ ! -e "$paused_file" ] || echo true
    ;;
  "annotate application.argoproj.io/cartlabs argocd.argoproj.io/skip-reconcile=true --overwrite")
    echo "$args" >> "$FAKE_KUBECTL_LOG"
    : > "$paused_file"
    ;;
  "annotate application.argoproj.io/cartlabs argocd.argoproj.io/skip-reconcile-")
    echo "$args" >> "$FAKE_KUBECTL_LOG"
    rm -f "$paused_file"
    ;;
  "get cronjob "*"-o name")
    [ "${FAKE_MISSING_CRONJOB:-0}" = 1 ] || echo cronjob.batch/cartlabs-reset
    ;;
  "get cronjob.batch/cartlabs-reset "*) echo true ;;
  "get deployment "*"component=api"*) echo deployment.apps/cartlabs-api ;;
  "get deployment "*"component=worker"*) echo deployment.apps/cartlabs-worker ;;
  "get deployment "*"component=web"*) ;;
  "get deployment "*"component=synthetic-traffic"*) echo deployment.apps/cartlabs-synthetic-traffic ;;
  "get deployment.apps/cartlabs-api "*) echo 2 ;;
  "get deployment.apps/cartlabs-worker "*) echo 1 ;;
  "get deployment.apps/cartlabs-synthetic-traffic "*) echo 0 ;;
  "get job/cartlabs-reset-stale") ;;
  "get pod "*) ;;
  "scale "*|"rollout status "*|"create job "*|"logs job/"*|"delete job/"*)
    echo "$args" >> "$FAKE_KUBECTL_LOG"
    ;;
  "wait --for=delete pod "*) ;;
  "wait --for=condition=Complete job/"*)
    echo "$args" >> "$FAKE_KUBECTL_LOG"
    [ "${FAKE_FAIL_JOB:-0}" != 1 ]
    ;;
  *)
    echo "unexpected kubectl call: $args" >&2
    exit 1
    ;;
esac
EOF
chmod +x "$work_dir/bin/kubectl"

run_reset() {
  PATH="$work_dir/bin:$PATH" \
    HOME="$work_dir" \
    K3S_STATE_DIR="$work_dir/state" \
    FAKE_KUBECTL_LOG="$work_dir/kubectl.log" \
    "$@" sh tests/deployment/k3s-local.sh reset
}

: > "$work_dir/kubectl.log"
run_reset
grep -q '^scale deployment.apps/cartlabs-api --replicas=0$' "$work_dir/kubectl.log"
grep -q '^scale deployment.apps/cartlabs-api --replicas=2$' "$work_dir/kubectl.log"
grep -q '^create job cartlabs-reset-.* --from=cronjob/cartlabs-reset$' "$work_dir/kubectl.log"
grep -q '^logs job/cartlabs-reset-.* --all-containers=true --prefix$' "$work_dir/kubectl.log"
grep -q '^delete job/cartlabs-reset-.* --ignore-not-found=true$' "$work_dir/kubectl.log"
[ ! -e "$work_dir/state/k3s-cartlabs-cartlabs-reset-replicas" ]
# Argo CD self-heal paused before first scale-down, resumed after last restore.
pause_line=$(grep -n 'skip-reconcile=true' "$work_dir/kubectl.log" | cut -d: -f1)
resume_line=$(grep -n 'skip-reconcile-$' "$work_dir/kubectl.log" | cut -d: -f1)
first_scale=$(grep -n '^scale ' "$work_dir/kubectl.log" | head -1 | cut -d: -f1)
last_scale=$(grep -n '^scale ' "$work_dir/kubectl.log" | tail -1 | cut -d: -f1)
if [ -z "$pause_line" ] || [ -z "$resume_line" ] || \
    [ "$pause_line" -gt "$first_scale" ] || [ "$resume_line" -lt "$last_scale" ]; then
  echo 'reset must pause Argo CD reconcile around scale-down and restore' >&2
  exit 1
fi
[ ! -e "$work_dir/kubectl.log.paused" ]

: > "$work_dir/kubectl.log"
run_reset env FAKE_NO_ARGOCD=1
if grep -q 'skip-reconcile' "$work_dir/kubectl.log"; then
  echo 'reset without Argo CD Application must not annotate' >&2
  exit 1
fi

: > "$work_dir/kubectl.log"
if run_reset env FAKE_FAIL_JOB=1 >"$work_dir/job-failure.log" 2>&1; then
  echo 'failed reset Job must fail command' >&2
  exit 1
fi
grep -q '^logs job/cartlabs-reset-' "$work_dir/kubectl.log"
grep -q '^scale deployment.apps/cartlabs-worker --replicas=1$' "$work_dir/kubectl.log"
[ ! -e "$work_dir/kubectl.log.paused" ] || { echo 'failed reset must resume Argo CD' >&2; exit 1; }
[ ! -e "$work_dir/state/k3s-cartlabs-cartlabs-reset-replicas" ]

printf '%s %s\n' deployment.apps/cartlabs-api 2 > "$work_dir/state/k3s-cartlabs-cartlabs-reset-replicas"
printf '%s\n' cartlabs-reset-stale > "$work_dir/state/k3s-cartlabs-cartlabs-reset-replicas-job"
: > "$work_dir/kubectl.log"
: > "$work_dir/kubectl.log.paused"
run_reset
[ ! -e "$work_dir/kubectl.log.paused" ] || { echo 'recovery must resume Argo CD' >&2; exit 1; }
grep -q '^wait --for=condition=Complete job/cartlabs-reset-stale --timeout=6m$' "$work_dir/kubectl.log"
grep -q '^scale deployment.apps/cartlabs-api --replicas=2$' "$work_dir/kubectl.log"
if grep -q '^create job ' "$work_dir/kubectl.log"; then
  echo 'recovery must not start another reset' >&2
  exit 1
fi
[ ! -e "$work_dir/state/k3s-cartlabs-cartlabs-reset-replicas" ]
[ ! -e "$work_dir/state/k3s-cartlabs-cartlabs-reset-replicas-job" ]

if run_reset env FAKE_MISSING_CRONJOB=1 >"$work_dir/missing-cronjob.log" 2>&1; then
  echo 'missing reset CronJob must fail command' >&2
  exit 1
fi

exec 8>"$work_dir/state/k3s-cartlabs-cartlabs.lock"
flock -n 8
if run_reset >"$work_dir/lock-contention.log" 2>&1; then
  echo 'concurrent reset must fail command' >&2
  exit 1
fi
flock -u 8
exec 8>&-

echo 'k3s reset regression checks passed.'
