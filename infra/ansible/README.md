# Debian home-server configuration

Ansible configures Debian 12+ laptop with checksum-verified k3s, pinned Helm 4,
operator kubectl access, embedded-etcd snapshots, host hardening, Traefik
forwarded-header trust, and optional cloudflared. No CI runner: deploys are
pulled by Argo CD (see `docs/gitops.md`).

```bash
cp inventory.example.yml inventory.yml
cp group_vars/all.example.yml group_vars/all.yml
export CLOUDFLARE_TUNNEL_TOKEN='...'
ansible-playbook -i inventory.yml playbook.yml
```

Set `cloudflared_enabled: true` only after remotely managed tunnel maps
`cartlabs.christofletjhai.dev` to `http://localhost:80`. Token is written root-only to
`/etc/cloudflared/token`; never store it in vars files or Git.

Inventory and real group vars remain ignored. Verify SSH host key out of band.
Keep Kubernetes API and Traefik ports off WAN firewall.
