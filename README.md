# Cartlabs

Cartlabs is a multi-vendor marketplace where buyers shop across independent
stores, pay once, then track each seller order separately. Sellers manage
stores, products, inventory, and fulfillment. Admins verify stores, enforce
listings, manage users, and inspect marketplace activity.

System uses Next.js, Go, PostgreSQL, Redis, RabbitMQ, and gRPC. Marketplace core
stays transactional in Go/PostgreSQL. Text search runs as an extracted service
with independent persistence, event-driven projection, and PostgreSQL fallback.

Cartlabs runs locally with Docker Compose or on single-node k3s through Helm,
Traefik, and Cloudflare Tunnel. Payments use signed mock-provider webhooks; no
real money moves.

## Prerequisites

- Go 1.26+
- Node.js 24+
- pnpm 10+
- Docker with Compose v2

## Local development

```bash
cp .env.example .env
make setup
make compose-up
make migrate
make dev
```

`make dev` runs in foreground. After search starts, run this from another
terminal in repository root:

```bash
make seed
```

Useful commands:

```bash
make help
make check
make reset
make web-e2e
```

`make test` runs Go tests, frontend type checking, and Vitest. `make web-e2e`
runs Playwright browser coverage with mocked API boundaries. `make check`
regenerates contracts, lints, tests, and builds.

## Home-server k3s

Persistent demo runs on an existing or Ansible-provisioned Debian k3s host
behind Traefik; Cloudflare Tunnel publishes it without opening inbound WAN
ports. Delivery is GitOps: merge to `master` -> CI publishes `sha-<commit>`
images and commits them to
[`homelab-gitops`](https://github.com/christolx/homelab-gitops) -> Argo CD
syncs. No cluster credentials in CI, no plain secrets in Git.

```bash
make k3s-status   # on the node: Argo CD app + workloads
make k3s-reset    # guarded demo reset (pauses Argo CD self-heal)
```

`full` mode hosts web and backend in k3s; `backend` mode (live) serves the API
for a Vercel-hosted web app. See [`docs/gitops.md`](./docs/gitops.md) for
delivery,
[`docs/k3s-setup.md`](./docs/k3s-setup.md) for host setup, and
[`docs/platform.md`](./docs/platform.md) for topology, reset, rollback, and
recovery limits.

Documentation lives in [`docs/`](./docs/README.md). REST contract lives in
[`api/openapi/openapi.yaml`](./api/openapi/openapi.yaml).
Role journeys live in [`docs/e2e-flow.md`](./docs/e2e-flow.md).

## Demo accounts

Set `DEMO_MODE=true` to enable role quick-login. Deterministic local/demo
credentials use password `demo-pass-123`:

| Role | Email |
| --- | --- |
| Buyer | `buyer@demo.cartlabs.local` |
| Seller | `seller@demo.cartlabs.local` |
| Admin | `admin@demo.cartlabs.local` |

Quick-login remains disabled by default and cannot be enabled with production's
local fallback token secret.
