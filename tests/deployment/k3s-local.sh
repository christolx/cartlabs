#!/bin/sh
# Host-side operations for the Argo CD-managed home-server release.
# Deploys happen through homelab-gitops; this script never installs or upgrades.
set -eu

action=${1:-}
namespace=${K3S_NAMESPACE:-cartlabs}
release=${K3S_RELEASE:-cartlabs}
argocd_namespace=${K3S_ARGOCD_NAMESPACE:-argocd}
argocd_app=${K3S_ARGOCD_APP:-$release}
argocd_skip=argocd.argoproj.io/skip-reconcile

usage() {
  echo "usage: $0 {reset|status|logs}" >&2
  exit 2
}

acquire_mutation_lock() {
  state_dir=${K3S_STATE_DIR:-${XDG_STATE_HOME:-$HOME/.local/state}/cartlabs}
  mkdir -p "$state_dir"
  chmod 700 "$state_dir"
  lock_file=$state_dir/k3s-$namespace-$release.lock
  exec 9>"$lock_file"
  flock -n 9 || {
    echo "another k3s mutation is running for $namespace/$release" >&2
    exit 1
  }
}

restore_replicas() {
  replicas_file=$1
  restore_failed=0
  while read -r deployment count; do
    [ -n "$deployment" ] || continue
    if ! kubectl -n "$namespace" scale "$deployment" --replicas="$count"; then
      echo "failed to restore $deployment to $count replicas" >&2
      restore_failed=1
    fi
  done < "$replicas_file"
  while read -r deployment count; do
    [ -n "$deployment" ] || continue
    if [ "$count" -gt 0 ] && ! kubectl -n "$namespace" rollout status "$deployment" --timeout=5m; then
      echo "failed waiting for restored $deployment" >&2
      restore_failed=1
    fi
  done < "$replicas_file"
  [ "$restore_failed" -eq 0 ]
}

# Self-heal would undo the reset scale-down. Patching syncPolicy is reverted by the
# root app-of-apps, so pause through skip-reconcile, which Git does not own.
pause_gitops() {
  kubectl -n "$argocd_namespace" get "application.argoproj.io/$argocd_app" >/dev/null 2>&1 || return 0
  kubectl -n "$argocd_namespace" annotate "application.argoproj.io/$argocd_app" "$argocd_skip=true" --overwrite
}

resume_gitops() {
  paused=$(kubectl -n "$argocd_namespace" get "application.argoproj.io/$argocd_app" \
    -o jsonpath='{.metadata.annotations.argocd\.argoproj\.io/skip-reconcile}' 2>/dev/null) || return 0
  [ -n "$paused" ] || return 0
  kubectl -n "$argocd_namespace" annotate "application.argoproj.io/$argocd_app" "$argocd_skip-"
}

reset_cluster() {
  replicas_file=$state_dir/k3s-$namespace-$release-reset-replicas
  job_file=$replicas_file-job
  if [ -s "$replicas_file" ]; then
    echo "recovering interrupted reset"
    recovery_result=0
    if [ -s "$job_file" ]; then
      IFS= read -r stale_job < "$job_file"
      if kubectl -n "$namespace" get "job/$stale_job" >/dev/null 2>&1; then
        kubectl -n "$namespace" wait --for=condition=Complete "job/$stale_job" --timeout=6m || recovery_result=$?
        kubectl -n "$namespace" logs "job/$stale_job" --all-containers=true --prefix || true
        delete_result=0
        kubectl -n "$namespace" delete "job/$stale_job" --ignore-not-found=true || delete_result=$?
        if [ "$delete_result" -eq 0 ]; then
          rm -f "$job_file"
        else
          recovery_result=$delete_result
        fi
      else
        rm -f "$job_file"
      fi
    fi
    restore_replicas "$replicas_file" || {
      echo "replica recovery failed; retained $replicas_file" >&2
      exit 1
    }
    rm -f "$replicas_file"
    resume_gitops || { echo "failed to resume Argo CD reconcile for $argocd_app" >&2; exit 1; }
    [ "$recovery_result" -eq 0 ] || {
      echo "interrupted reset Job did not complete cleanly" >&2
      exit "$recovery_result"
    }
    echo "interrupted reset recovered; no new reset started"
    return
  fi

  cronjobs=$(kubectl -n "$namespace" get cronjob \
    -l "app.kubernetes.io/instance=$release,app.kubernetes.io/component=reset" \
    -o name)
  set -- $cronjobs
  [ "$#" -eq 1 ] || {
    echo "expected one reset CronJob for $namespace/$release; found $#" >&2
    exit 1
  }
  reset_cronjob=$1
  reset_cronjob_name=${reset_cronjob#*/}
  [ "$(kubectl -n "$namespace" get "$reset_cronjob" -o jsonpath='{.spec.suspend}')" = true ] || {
    echo "reset CronJob must be suspended: $reset_cronjob" >&2
    exit 1
  }

  replicas_tmp=$replicas_file.tmp.$$
  : > "$replicas_tmp"
  for component in api worker web synthetic-traffic; do
    deployments=$(kubectl -n "$namespace" get deployment \
      -l "app.kubernetes.io/instance=$release,app.kubernetes.io/component=$component" \
      -o name)
    set -- $deployments
    case "$component:$#" in
      api:1|worker:1|web:0|web:1|synthetic-traffic:0|synthetic-traffic:1) ;;
      api:0|worker:0)
        rm -f "$replicas_tmp"
        echo "missing required $component Deployment for $namespace/$release" >&2
        exit 1
        ;;
      *)
        rm -f "$replicas_tmp"
        echo "expected at most one $component Deployment for $namespace/$release; found $#" >&2
        exit 1
        ;;
    esac
    if [ "$#" -eq 1 ]; then
      count=$(kubectl -n "$namespace" get "$1" -o jsonpath='{.spec.replicas}')
      case "$count" in ''|*[!0-9]*) rm -f "$replicas_tmp"; echo "invalid replica count for $1" >&2; exit 1 ;; esac
      printf '%s %s\n' "$1" "$count" >> "$replicas_tmp"
    fi
  done
  mv "$replicas_tmp" "$replicas_file"

  reset_job=
  finish_reset() {
    result=$?
    trap - 0 HUP INT TERM
    if [ -n "$reset_job" ] && ! kubectl -n "$namespace" delete "job/$reset_job" --ignore-not-found=true; then
      [ "$result" -ne 0 ] || result=1
      echo "failed to delete reset Job: $reset_job" >&2
    else
      rm -f "$job_file"
    fi
    if ! restore_replicas "$replicas_file"; then
      [ "$result" -ne 0 ] || result=1
      echo "replica restoration incomplete; retained $replicas_file" >&2
    else
      rm -f "$replicas_file"
    fi
    if ! resume_gitops; then
      [ "$result" -ne 0 ] || result=1
      echo "failed to resume Argo CD reconcile for $argocd_app" >&2
    fi
    exit "$result"
  }
  trap finish_reset 0
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 143' TERM

  pause_gitops
  while read -r deployment count; do
    kubectl -n "$namespace" scale "$deployment" --replicas=0
  done < "$replicas_file"

  pod_selector="app.kubernetes.io/instance=$release,app.kubernetes.io/component in (web,api,worker,synthetic-traffic)"
  kubectl -n "$namespace" wait --for=delete pod -l "$pod_selector" --timeout=3m
  remaining=$(kubectl -n "$namespace" get pod -l "$pod_selector" --no-headers | wc -l | tr -d ' ')
  [ "$remaining" -eq 0 ] || {
    echo "application pods still running after scale-down: $remaining" >&2
    exit 1
  }

  reset_job=cartlabs-reset-$(date +%s)-$$
  printf '%s\n' "$reset_job" > "$job_file"
  kubectl -n "$namespace" create job "$reset_job" --from="cronjob/$reset_cronjob_name"
  job_result=0
  kubectl -n "$namespace" wait --for=condition=Complete "job/$reset_job" --timeout=6m || job_result=$?
  kubectl -n "$namespace" logs "job/$reset_job" --all-containers=true --prefix || true
  [ "$job_result" -eq 0 ] || {
    echo "reset Job failed or timed out: $reset_job" >&2
    exit "$job_result"
  }
}

valid_name() {
  case "$1" in
    ''|*[!a-z0-9-]*|-*|*-) return 1 ;;
  esac
}

need_command() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "missing command: $1" >&2
    exit 1
  }
}

valid_name "$namespace" || { echo "invalid K3S_NAMESPACE: $namespace" >&2; exit 1; }
valid_name "$release" || { echo "invalid K3S_RELEASE: $release" >&2; exit 1; }

case "$action" in
  reset)
    for command_name in kubectl flock; do need_command "$command_name"; done
    acquire_mutation_lock
    reset_cluster
    ;;
  status)
    need_command kubectl
    kubectl -n "$argocd_namespace" get "application.argoproj.io/$argocd_app" || true
    kubectl -n "$namespace" get pods,jobs,ingress,pvc
    ;;
  logs)
    need_command kubectl
    if [ -n "${K3S_LOG_COMPONENT:-}" ]; then
      selector="app.kubernetes.io/instance=$release,app.kubernetes.io/component=$K3S_LOG_COMPONENT"
    else
      selector="app.kubernetes.io/instance=$release"
    fi
    kubectl -n "$namespace" logs -l "$selector" --all-containers=true --prefix --tail=200 -f --max-log-requests=30
    ;;
  *) usage ;;
esac
