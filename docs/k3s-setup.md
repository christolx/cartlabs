# Local k3s setup

Short answer: choose one host path, provision the host, then hand deploys to
Argo CD ([GitOps delivery](./gitops.md)). No deploy commands run from here.

Use the existing-host path when k3s and deployment tools already work. Use the
Ansible path for a new Debian machine or when the repository should own host
configuration, hardening, snapshots, and Cloudflare Tunnel setup.

## Path A: existing k3s host

Ansible is not required when the machine already has:

- a working single-node k3s cluster with Traefik enabled;
- `kubectl`, Helm, and `sha256sum` available to the operator;
- a kubeconfig that lets `kubectl` manage the cluster; and
- enough CPU, memory, and storage for the complete Cartlabs stack.

Verify access:

```bash
kubectl get --raw=/readyz
helm version
```

If `kubectl` is not installed separately but k3s is local, install the kubectl
CLI or create a `kubectl` wrapper backed by `k3s kubectl`. A shell alias is not
enough because the lifecycle scripts run in a separate shell.

Skip to [Prepare release config](#prepare-release-config).

## Path B: new Debian host with Ansible

Use Debian 12 or newer. From an operator machine with Ansible, copy the ignored
host config. The playbook installs pinned Helm 4 and configures `kubectl` on the
target host; an external operator machine still needs its own copies:

```bash
cp infra/ansible/inventory.example.yml infra/ansible/inventory.yml
cp infra/ansible/group_vars/all.example.yml infra/ansible/group_vars/all.yml
```

Set real SSH host and user in `infra/ansible/inventory.yml`:

```yaml
all:
  children:
    k3s:
      hosts:
        cartlabs-home:
          ansible_host: 192.168.1.20
          ansible_user: operator
```

Keep `cloudflared_enabled: false` for LAN-only use. For public access, create a
remotely managed Cloudflare Tunnel, route the public hostname to
`http://localhost:80`, then set:

```yaml
cloudflared_enabled: true
```

Export the tunnel token only in the provisioning shell:

```bash
export CLOUDFLARE_TUNNEL_TOKEN='replace-with-real-token'
```

Provision the host:

```bash
ansible-playbook \
  -i infra/ansible/inventory.yml \
  infra/ansible/playbook.yml
```

Ansible installs pinned checksum-verified k3s and Helm 4, a k3s-backed `kubectl`
command with private kubeconfig access for the SSH/local operator, host
prerequisites, hardening, embedded-etcd snapshots, and Traefik forwarded-header
trust. When enabled, it also installs `cloudflared` as a systemd service.

Before deploying from another machine, securely copy
`/etc/rancher/k3s/k3s.yaml`, change its server address from loopback to the
host's trusted LAN or VPN address, and export that copy as `KUBECONFIG`. Never
expose Kubernetes port `6443` to the WAN.

Verify access:

```bash
kubectl get --raw=/readyz
helm version
```

## Deploy

Deploys are pull-based: Argo CD on the host syncs
[`homelab-gitops`](https://github.com/christolx/homelab-gitops). Bootstrap Argo
CD once with that repo's README, then merging to `master` deploys. Mode
(`full`/`backend`), hostname, and image tag live in
`homelab-gitops/workloads/cartlabs/values.yaml`; Secrets are sealed there.
See [GitOps delivery](./gitops.md).

Inspect status and logs:

```bash
make k3s-status
K3S_LOG_COMPONENT=api make k3s-logs
```

Before enabling Cloudflare Tunnel, test Traefik locally using the configured
hostname:

```bash
curl -H 'Host: cartlabs.christofletjhai.dev' \
  http://127.0.0.1/api/backend/health/ready
```

Backend mode health path reaches API directly:

```bash
curl -H 'Host: api-cartlabs.christofletjhai.dev' \
  http://127.0.0.1/api/v1/health/ready
```

When running that command from a different LAN machine, replace `127.0.0.1`
with the k3s host address.

For public backend mode, configure Cloudflare Tunnel public hostname:

```text
Hostname: api-cartlabs.christofletjhai.dev
Service URL: http://localhost:80
HTTP Host Header: api-cartlabs.christofletjhai.dev
```

DNS hostname, HTTP Host Header, and `global.domain` must match.

## Daily demo reset

Run reset from a host account with `kubectl` access. Cron needs explicit UTC,
command path, kubeconfig, and writable state/log locations. Replica recovery
state and lifecycle lock live under `K3S_STATE_DIR`.

```bash
sudo install -d -o "$USER" -g "$(id -gn)" -m 0700 /var/lib/cartlabs
sudo install -o "$USER" -g "$(id -gn)" -m 0600 /dev/null /var/log/cartlabs-reset.log
```

Install in that account's crontab, adjusting kubeconfig path when needed:

```cron
CRON_TZ=UTC
PATH=/usr/local/bin:/usr/bin:/bin
KUBECONFIG=/home/operator/.kube/config
0 3 * * * cd /opt/cartlabs && K3S_STATE_DIR=/var/lib/cartlabs /usr/bin/make k3s-reset >> /var/log/cartlabs-reset.log 2>&1
```

Keep Helm reset CronJob suspended. `make k3s-reset` refuses overlap, missing or
active reset CronJob, missing API/worker Deployments, and incomplete pod
shutdown. It pauses Argo CD reconcile for the window and restores recorded
replicas after success, failure, or next-run recovery. Configure log rotation
for `/var/log/cartlabs-reset.log`.

## Local disposable deployment test

`make k3s-e2e` is a different path. It builds and imports local images into a
disposable namespace, tests install and upgrade, then removes the namespace.
Use it for deployment validation, not a persistent local installation:

```bash
make k3s-e2e
```

See [platform runbook](./platform.md) for architecture, proxy trust, rollback,
reset maintenance, and recovery limits.
