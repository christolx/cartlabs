# Delivery

## Environments

| Environment | Runtime | Purpose |
| --- | --- | --- |
| Local | Docker Compose | Fast development |
| Deployment test | Disposable local k3s | `make k3s-e2e` |
| Demo backend | Persistent Debian laptop k3s | Full or backend-only release, Argo CD managed |
| Demo web (optional) | Vercel | Next.js web and same-origin BFF |

`make k3s-e2e` builds/imports `:local` images with pull policy `Never`, refuses
namespace reuse, and removes namespace afterward. Never use it as persistent
server deployment.

Default-branch and tag delivery builds runtime images on GitHub-hosted runners
and publishes immutable full-SHA GHCR tags with SBOM/provenance. On `master`,
`promote` commits the new chart SHA + image tag to `homelab-gitops`; Argo CD on
the node pulls and syncs. CI has no cluster credentials. See
[GitOps delivery](./gitops.md).

There is one image per deployed service: `api`, `worker`, `search`,
`mock-payment`, `synthetic-traffic` and `web`. One-shot tools ship inside the
image of the service that owns their data and run by overriding the command:
`migrate`, `seed` and `reset` in `api`, `replay` in `worker`, and
`search-migrate` and `search-reindex` in `search`, which stays its own image as
an extracted microservice.

Secrets live sealed in `homelab-gitops`; plain values never enter Git or CI.
Rotate: re-seal, bump `global.secretRevision` to roll affected Pods, commit.

Cloudflare owns public DNS/TLS/tunnel. Traefik origin remains HTTP. Helm's
external HTTPS value controls Secure cookies independently from origin TLS.
Forwarded client IP crosses BFF/API only through authenticated internal headers.

## Vercel web with k3s backend

Run k3s in backend mode (`web.enabled=false`, `ingress.target=api` in
`homelab-gitops` values) with hostname `api-cartlabs.christofletjhai.dev`. Configure Vercel production environment:

```dotenv
API_INTERNAL_URL=https://api-cartlabs.christofletjhai.dev/api/v1
TRUSTED_PROXY_TOKEN=<same-value-as-k3s>
NEXT_PUBLIC_CLOUDINARY_CLOUD_NAME=<cloud-name>
NEXT_PUBLIC_CLOUDINARY_UPLOAD_PRESET=<restricted-unsigned-preset>
```

Keep browser calls on existing `/api/backend/*` BFF path. Browser remains
same-origin -> no CORS change. `TRUSTED_PROXY_TOKEN` must match k3s secret so API
accepts BFF client-IP assertion. Store all values in Vercel environment config,
never Git.

`apps/web/vercel.json` pins functions to `sin1` (Singapore), close to the k3s
backend. Default `iad1` sends every server-rendered page across the Pacific
twice. File applies only when Vercel project root directory is `apps/web`.

Vercel preview deployments need same variables assigned to Preview environment
to reach shared demo backend. Previews then share demo data, accounts/session
store, rate limits, reset windows, and backend availability. Omit preview
variables when untrusted preview code must not access demo backend. Refresh
cookies remain isolated to each Vercel deployment origin because browser talks
only to BFF.

Reset is maintenance-window work. Host command pauses Argo CD reconcile,
removes public/synthetic traffic during reset, and restores replicas through
failure trap.

Required verification before merge:

```bash
make check
make web-e2e
make platform-check
make integration-test   # after make compose-up migrate seed
```

CI workflows:

| Workflow | Runs on | What |
| --- | --- | --- |
| `checks.yml` | PRs; called by delivery | Lint, unit tests, build, codegen drift, Hurl API workflows, integration tests, Playwright, Dockerfile builds (api, web), Helm/Ansible checks, Trivy secret/misconfig scan. Docs-only PRs skip the heavy jobs. The `ok` job is the required status check on `master`. |
| `vulns.yml` | Nightly, manual; called by delivery | `make security` (govulncheck, `pnpm audit` at critical) and HIGH/CRITICAL Trivy image scans for api and web. Kept off PRs so a new advisory doesn't block unrelated work. |
| `delivery.yml` | Push to `master`, `v*` tags | `checks` + `vulns` -> publish images -> promote via GitOps. |

See [local k3s setup](./k3s-setup.md) for installation and deployment commands.
See [platform runbook](./platform.md) for proxy trust, rollback, and recovery
limits.
