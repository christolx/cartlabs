# GitOps delivery

Short answer: merge to `master` -> CI publishes `sha-<commit>` images -> CI
commits the new chart revision + image tag to
[`homelab-gitops`](https://github.com/christolx/homelab-gitops) -> Argo CD on
`omenmotion` pulls and syncs. CI holds no cluster credentials; Git holds no
plain secrets. Decision record: [ADR 0003](./adr/0003-gitops-argo-cd.md).

## Repos

| Repo | Owns |
| --- | --- |
| `cartlabs` | Code, images, Helm chart (`deploy/helm`) |
| `homelab-gitops` | What runs where: Argo CD config, Applications, values, sealed Secrets |

`homelab-gitops/apps/cartlabs.yaml` takes the chart from `cartlabs@<sha>` and
values + sealed Secrets from `homelab-gitops`. CI bumps chart SHA and
`global.imageTag` in one commit -> one commit = one release.

## Release flow

1. On push to `master`, `delivery.yml` first runs the reusable `checks.yml`
   and `vulns.yml` workflows; nothing publishes unless both pass. Docs-only
   pushes skip delivery. `publish` then builds and pushes every runtime image.
2. `promote` (master only) checks out `homelab-gitops` with the
   `GITOPS_DEPLOY_KEY` deploy key (write access to that repo only), bumps both
   SHAs, commits `chore(cartlabs): promote <sha>`, pushes.
3. Argo CD polls Git every 3 min and syncs:

   | Wave | What |
   | --- | --- |
   | -2 | SealedSecrets -> Secrets |
   | -1 | PostgreSQL, RabbitMQ, Redis |
   | 0 | `Sync` hooks: migrate, search-migrate |
   | 1 | Deployments (+ observability PVCs) |
   | PostSync | search-reindex, smoke test |

4. Failed smoke = failed sync -> Discord alert. Success -> Discord "synced and
   healthy" once per revision.

Chart runs with `hooks.mode=argocd`; see [chart README](../deploy/helm/README.md)
for why Helm hooks are swapped out.

## Operations

| Task | How |
| --- | --- |
| Deploy | Merge to `master`. |
| Rollback | `git revert` the promote commit in `homelab-gitops`. |
| Drift | `kubectl edit`/`scale` is reverted by self-heal within seconds. |
| Status | `make k3s-status`, Argo CD UI, or `kubectl -n argocd get applications`. |
| Logs | `K3S_LOG_COMPONENT=api make k3s-logs` |
| Config change | Edit `workloads/cartlabs/values.yaml` in `homelab-gitops`, commit. |
| Secret rotation | Re-seal (see `homelab-gitops` README), bump `global.secretRevision`, commit. |
| Demo reset | `make k3s-reset` on the node (pauses Argo CD for the window, see below). |
| Fresh install seed | `kubectl -n cartlabs create job cartlabs-seed-once --from=cronjob/cartlabs-reset` |

### Reset and self-heal

Reset scales public Deployments to zero; self-heal would scale them straight
back. `make k3s-reset` sets `argocd.argoproj.io/skip-reconcile=true` on the
`cartlabs` Application for the window and removes it after replicas are
restored (also on failure and on next-run recovery). Patching
`spec.syncPolicy` instead does not work: the root app-of-apps owns that field
and reverts it.

## Access

| Host | Route | Guard |
| --- | --- | --- |
| `api-cartlabs.christofletjhai.dev` | Tunnel -> Traefik -> API | Public |
| `argocd.christofletjhai.dev` | Tunnel -> Traefik -> argocd-server | Cloudflare Access (owner) + Argo login |
| `grafana.christofletjhai.dev` | Tunnel -> Traefik -> Grafana | Cloudflare Access (owner) + Grafana login |

App logins stay on: LAN clients can reach Traefik directly and bypass Access.

## Disaster recovery

The Sealed Secrets private key is the only thing Git cannot restore. Keep the
backup from `homelab-gitops` README off-cluster. Rebuild = provision host
([k3s setup](./k3s-setup.md)), restore sealing key, bootstrap Argo CD, seed once.
