# ADR 0003: GitOps delivery with Argo CD

## Status

Accepted. Supersedes the deployment part of [ADR 0001](./0001-demo-platform.md).

## Context

Delivery was push-based: a manual `workflow_dispatch` ran `helm upgrade` from a
self-hosted runner with a kubeconfig stored in GitHub secrets, and Secrets were
created imperatively per deploy. In practice the runner was never installed, so
deploys were `make k3s-up` on the node. No automatic deploy, no drift
detection, no alerting; cluster admin credentials were one CI compromise away.

The node (`omenmotion`, single-node k3s) also runs `foodlink`, so the delivery
mechanism should serve more than one project.

## Decision

- **Pull, not push.** Argo CD runs in the cluster and pulls desired state from
  Git. CI only writes to Git; it never holds cluster credentials.
- **Separate config repo.** `homelab-gitops` holds Applications, values and
  sealed Secrets for every workload on the node (app-of-apps). App repos keep
  code and charts. CI promotion = one commit bumping chart SHA + image tag ->
  rollback = `git revert`, audit trail = Git log.
- **Sealed Secrets.** Encrypted with the controller's public key, safe in a
  public repo, no external KMS or secret store to run. Chosen over SOPS+age
  (needs key distribution to Argo CD plus a plugin) and External Secrets (needs
  a backing secret store this homelab does not have). Cost: the controller key
  must be backed up off-cluster.
- **Argo-native hooks.** Argo CD renders Helm with `helm template` and cannot
  tell install from upgrade, so mapped Helm hooks run twice or in the wrong
  phase. Chart gains `hooks.mode=argocd`: migrations are `Sync` hooks after a
  data-store wave, seed is dropped (run once via reset Job), reindex and smoke
  test are `PostSync` so a failed smoke fails the sync.
- **Zero trust edge.** Argo CD and Grafana are published through Cloudflare
  Tunnel + Access (owner only) instead of a VPN; app logins stay on because the
  LAN reaches Traefik directly.

## Consequences

- Merge -> running in ~5 min with no human; drift is reverted by self-heal.
- Live workloads were adopted in place (metadata-only diff, no pod restarts,
  PVCs untouched) and Helm release records deleted; Helm CLI no longer manages
  the release. `make k3s-e2e` still uses plain Helm (`hooks.mode=helm`).
- Maintenance that changes live state (demo reset) must pause reconcile.
- Argo CD adds ~0.5 GiB RAM; acceptable on a 23 GiB node.
- Removed: runner deploy job, `KUBE_CONFIG_B64`/deploy secrets, Ansible runner
  role, `values-demo.yaml`, `make k3s-up/rebuild/down/purge`, `.env.k3s.local`.
