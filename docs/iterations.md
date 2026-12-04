# Next Iterations

Next DevOps iteration on top of completed [roadmap](./roadmap.md): GitOps
continuous delivery. Scope kept narrow on purpose -> depth over tool count.

## Baseline (today)

- CI: lint/test/build, Hurl API tests, image scan, Helm/Ansible validation.
- CD: GHCR `sha-<commit>` images + SBOM/provenance. Deploy = **manual**
  `workflow_dispatch` -> self-hosted runner -> `helm upgrade` with kubeconfig
  stored in GitHub secrets. Secrets created imperatively per deploy.
- Host `omenmotion` (Debian 13, k3s v1.36.3): 12 CPU, 23 GiB RAM (~3.7 GiB
  used), 445 GB disk. Helm release `cartlabs` rev 4, last deployed 2026-09-10.
  Backend mode (web on Vercel). No GH runner service installed -> deploys are
  local `make k3s-up`. `foodlink` ns also on cluster.
- Gaps: no auto deploy, no drift detection, DB backup disabled, no alerting.

## 1. GitOps CD with Argo CD

**Goal:** merge to `master` -> running in k3s, no human, no cluster creds in CI.
Implementation plan: [gitops-plan.md](./gitops-plan.md).
Status: implemented -> [gitops.md](./gitops.md), [ADR 0003](./adr/0003-gitops-argo-cd.md).

- Argo CD in k3s (`argocd` ns), exposed via Cloudflare Tunnel + Access.
- App-of-apps: manage `foodlink` too -> "platform for multiple projects" story.
- `deploy/gitops/` (or separate `cartlabs-gitops` repo): Argo `Application`
  pointing at `deploy/helm` + env values.
- CI after publish: bump `imageTag` in gitops values, commit (bot). Alt: Argo CD
  Image Updater watching GHCR.
- Secrets -> Sealed Secrets or SOPS+age in Git. Drop `KUBE_CONFIG_B64` and
  self-hosted runner deploy job.
- Map Helm hooks (migrate/seed jobs) -> Argo sync waves / `PreSync` hooks.
- Post-sync smoke test as `PostSync` hook; Argo notifications -> Discord/Telegram.
- **Done when:** commit -> auto sync -> smoke pass; manual `kubectl edit` gets
  reverted (self-heal); rollback = `git revert`.

## Constraints

- Single node, ~19 GiB RAM free -> Argo CD + Sealed Secrets fit easily.
  Still set requests/limits; Tempo biggest consumer today (~580 MiB).
