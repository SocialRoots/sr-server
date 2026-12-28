# Prod edge (Traefik)

This directory is the canonical source for the edge stack. On the server,
`/srv/docker/traefik/docker-compose.yml` and `/srv/docker/traefik/traefik.yml`
are symlinks to these files in the repo checkout, and `docker compose` runs
from `/srv/docker/traefik/`. Run the steps below **during the maintenance
window** (nginx must release 80/443 first).

## One-time setup

```bash
# data dirs
sudo mkdir -p /srv/data/traefik

# ACME state MUST be an existing file with mode 600 before first start;
# otherwise Docker creates a directory at the mount point and Traefik fails.
sudo install -m 600 /dev/null /srv/data/traefik/acme.json

# shared networks (both are `external: true` in the compose files, so compose
# will NOT create them)
docker network create infra-web
docker network create infra-db
```

## Window

```bash
sudo systemctl stop nginx && sudo systemctl disable nginx   # free 80/443

cd /srv/docker/traefik
docker compose up -d
docker compose logs -f traefik        # watch ACME issuance
```

Verify:
- `docker port traefik` shows 80/443/8080.
- `openssl s_client -connect socialroots.wicked.coop:443 -servername socialroots.wicked.coop </dev/null | openssl x509 -noout -subject -dates`
- Dashboard via tunnel: `ssh -L 8090:127.0.0.1:8090 sr-prod`, then http://localhost:8090

## How the data is stored

- `acme.json` (certificates + account key): `/srv/data/traefik/acme.json`,
  mounted into the container as `/acme.json`. Traefik initializes it on first
  run; it must stay mode 600 or Traefik refuses to start.
- Static config: `deploy/traefik/traefik.yml` in the repo checkout, symlinked
  as `/srv/docker/traefik/traefik.yml` (read-only mount).
- Dynamic config comes from Docker labels on the sr-server containers
  (`providers.docker.network: infra-web`).

## Notes

- The dashboard is bound to `127.0.0.1:8090` because the sr-server
  orchestrator owns 8080. That port must stay 8080: the sr-next image has
  `/api` + `/query` rewrites baked to `sr-orchestrator:8080` at build time.
- Mail entrypoints (25/465/993) are omitted; prod does not run the mail stack.
- The alias `prod.socialroots.io` and the `web.socialroots.io` host are
  added by the prod-only overlay `deploy/prod/prod-alias.yml`, symlinked as
  `/srv/docker/sr-server/prod-alias.yml`.
- `cert-dumper` was removed: nothing on prod consumes the exported cert files,
  and dumper v2.11.0 panics on Traefik 3.6's `acme.json` account key.
