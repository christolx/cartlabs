# Plan: GitOps CD

Implements [iterations](./iterations.md) item 1. Goal: merge to `master` ->
Argo CD deploys to `omenmotion` k3s. No human, no cluster creds in GitHub.

Two repos: `cartlabs` (app + chart) and `homelab-gitops` (what runs where).

## homelab-gitops layout

```
bootstrap/   argocd-values.yaml, root.yaml (app-of-apps)
apps/        Applications: argocd, sealed-secrets, cartlabs, foodlink
platform/    argocd ingress + notifications
workloads/
  cartlabs/  values.yaml (imageTag bumped by CI), secrets/*.sealed.yaml
  foodlink/  manifests rebuilt from live cluster
```

`apps/cartlabs.yaml` pulls chart from `cartlabs@<sha>` + values/secrets from
`homelab-gitops`. CI bumps chart sha + image tag together -> one commit = one
release; rollback = `git revert`.

## Phases

### 0. Trim cartlabs

- Remove MinIO (compose, `.env.example`, `AGENTS.md`). Unused; images on Cloudinary.
- Remove backup CronJob + `BACKUP_S3_*` + docs refs. Demo data is seeded and
  reset daily -> nothing to back up.
- Synthetic traffic: untouched for now.

### 1. Make chart Argo-safe

Argo can't tell install from upgrade, so current Helm hooks misbehave:

| Job | Problem under Argo | Fix |
|---|---|---|
| migrate, search-migrate | run twice per sync; fail on fresh install | `Sync` hook, after DB wave |
| seed | runs every sync, overwrites demo data | disable in gitops; run once manually |
| search-reindex | fine | `PostSync` |
| smoke test | `test` hook not run | `PostSync` -> failed smoke = failed sync |

Sync waves: DBs `-1`, migrations `0`, apps `1`. Gate behind `hooks.mode`
value so plain Helm (`make k3s-e2e`) still works.

### 2. Bootstrap Argo CD

- Install Argo CD (Helm), apply `root.yaml`; Argo then manages itself.
- Sealed Secrets controller. **Back up its key off-cluster.**
- Discord notifications on sync fail / degraded.

### 3. Adopt cartlabs (keep data)

1. Seal live Secrets into `workloads/cartlabs/secrets/`.
2. Add Application with auto-sync **off**.
3. `argocd app diff` -> no PVC/StatefulSet replacement.
4. Manual sync -> healthy -> enable auto-sync + prune + self-heal.
5. Delete old Helm release secrets.

### 4. Adopt foodlink

Rebuild manifests from live `last-applied-configuration`, seal secret, same
flow as phase 3. Image bumps stay manual.

### 5. Argo CD + Grafana behind Cloudflare Access

- `argocd.christofletjhai.dev`, `grafana-cartlabs.christofletjhai.dev`:
  Ingress -> tunnel hostname -> Access policy (owner email).
- Keep app logins too: LAN can reach Traefik directly, bypassing Access.
- Stretch: SSO via Access JWT (Grafana) / OIDC (Argo).

### 6. CI promotion

Replace `deploy` job in `delivery.yml` with `promote`: after images publish,
commit new sha to `homelab-gitops` (deploy key). Argo picks it up (~3 min poll).

### 7. Remove old deploy path

- Drop runner deploy job, `KUBE_CONFIG_B64` + GitHub secrets, `values-demo.yaml`,
  `make k3s-up/rebuild/down`. Keep `make k3s-e2e`.
- `make k3s-reset` scales to 0 -> pause Argo auto-sync during reset.
- Update docs + add ADR 0003 (GitOps with Argo CD).

## Done when

- [x] Merge -> new pods, no human.
- [x] Failed smoke -> failed sync + Discord alert.
- [x] Manual `kubectl edit` reverted automatically.
- [x] Rollback = `git revert`.
- [x] No kubeconfig/secrets in GitHub; no plain secrets in Git.
- [ ] Argo + Grafana require Access login. (Ingress + tunnel routes live; Access apps pending.)

## Decisions

- Access for CV visitors: owner-only.
- GHCR packages: public; `ghcr-pull` dropped.
- Synthetic traffic: enabled.
- Grafana host: `grafana.christofletjhai.dev` (not `grafana-cartlabs`).

## Interview talking points

- Push vs pull CD; why creds out of CI; why separate config repo.
- Helm hook -> Argo hook pitfalls; sync waves.
- Sealed Secrets vs SOPS vs External Secrets.
- Adopting live workloads without data loss.
- Zero trust (Tunnel + Access) vs VPN; JWT vs trusting headers.
