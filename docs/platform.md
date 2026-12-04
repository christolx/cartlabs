# Home-server k3s platform

For copy-paste installation and deployment steps, see
[Local k3s setup](./k3s-setup.md). This document explains platform design and
operational constraints.

Cartlabs backend runs persistently on one Debian 12+ laptop. Full mode also runs
web there. Backend mode allows Vercel-hosted web. Cloudflare Tunnel publishes
matching Helm hostname; no inbound WAN port is required.

```text
Full:    Browser -> Cloudflare -> cloudflared -> Traefik -> web BFF -> API
Backend: Browser -> Vercel web BFF -> Cloudflare -> cloudflared -> Traefik -> API
```

Cloudflare terminates public TLS. Traefik keeps host routing. Helm sets
`ingress.externalHTTPS=true`, so API emits Secure refresh cookies even though
origin Ingress uses HTTP. This is single-node demo infrastructure, not HA.

## Provision host

Install Debian, create sudo-capable operator, enable SSH only on trusted LAN/VPN,
then copy Ansible examples:

```bash
cp infra/ansible/inventory.example.yml infra/ansible/inventory.yml
cp infra/ansible/group_vars/all.example.yml infra/ansible/group_vars/all.yml
```

Create remotely managed Cloudflare Tunnel. Dashboard public hostname must route
`cartlabs.christofletjhai.dev` to `http://localhost:80`. Export token only for
provisioning, enable role in ignored group vars, run playbook:

```bash
export CLOUDFLARE_TUNNEL_TOKEN='...'
ansible-playbook -i infra/ansible/inventory.yml infra/ansible/playbook.yml
```

Ansible installs checksum-verified k3s, embedded-etcd snapshots, Traefik trust
for host tunnel path, official Cloudflare APT package, root-only token file, and
systemd service. Never expose ports 80, 443, or 6443 to
WAN; tunnel uses outbound connections.

## Deploy and lifecycle

Argo CD pulls releases from `homelab-gitops`; see [GitOps delivery](./gitops.md).

```bash
make k3s-status   # Argo CD Application + pods/jobs/ingress/PVCs
make k3s-logs     # K3S_LOG_COMPONENT=api narrows stream
make k3s-reset    # guarded demo reset, pauses Argo CD self-heal
```

`full` mode hosts web + backend; `backend` (live today) sets `web.enabled=false`
and `ingress.target=api`. Both are values in `homelab-gitops`. Observability is
on; synthetic traffic is a value too. Grafana is published at
`grafana-cartlabs.christofletjhai.dev` behind Cloudflare Access, or locally:

```bash
kubectl -n cartlabs port-forward service/cartlabs-grafana 3001:3000
```

## Proxy trust chain

`cloudflared` is only origin client. k3s Traefik trusts `X-Forwarded-*` from
loopback and node address, not arbitrary peers. Web BFF validates first
`X-Forwarded-For` address and converts it to internal `X-Cartlabs-Client-IP`.
API accepts that header only with matching `TRUSTED_PROXY_TOKEN`; otherwise
rate limiting uses direct socket peer. Never expose web service directly outside
trusted host path.

## Reset maintenance

Reset drops/recreates demo tables. Host command `make k3s-reset` scales each
present public web, API, worker, and synthetic Deployment to zero, runs reset
Job, then restores replicas even on failure. Missing web Deployment in backend
mode is ignored. Argo CD reconcile is paused (`skip-reconcile`) for the window so
self-heal does not scale pods back. Shared lock prevents overlapping resets;
durable replica state supports recovery after interruption. Expect maintenance
downtime; this is not zero-downtime reset. Never run host-side `make reset` for
cluster data.

## Recovery

Roll back with `git revert` of the promote commit in `homelab-gitops`; PostSync
smoke test gates every sync. Migrations remain forward-only. k3s stores twice-daily embedded-etcd
snapshots locally; copy snapshots off laptop before claiming disaster recovery.
No database backup: demo data is deterministic seed data; reset restores it.

Single laptop means disk, power, network, and control plane share one failure
domain. Keep Debian, cloudflared, k3s, images, and snapshots patched/monitored.
