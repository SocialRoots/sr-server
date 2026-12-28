# Deployment files

Two stacks, two compose projects:

## App stack — `docker-compose.yml` (repo root)

Base stack: redis, orchestrator, rs-* services, sr-email, sr-next, sr-web.
Runs from `/srv/docker/sr-server/` on a server (compose files and `.env` are
symlinks/copies; `.env` is never tracked).

Overlays applied with `-f`, in this order:

- `docker-compose-traefik.yml` — alpha/prod: external `infra-db` / `infra-web`
  networks, `sr-internal`, `/srv/data/...` volumes, and the Traefik router
  labels on the app services (it does **not** run Traefik).
- `deploy/prod/prod-alias.yml` — prod only: extra routers for
  `prod.socialroots.io` and the `web.socialroots.io` host.

```bash
cd /srv/docker/sr-server
docker compose \
  -f docker-compose.yml \
  -f docker-compose-traefik.yml \
  -f prod-alias.yml \
  --env-file .env up -d
```

## Edge stack — `deploy/traefik/`

Traefik container + static config, its own compose project (`infra-traefik`),
attached to the external `infra-web` network. On the server it runs from
`/srv/docker/traefik/` with both files symlinked into this directory.
See `deploy/traefik/README.md`.

Keeping the edge separate means restarts/upgrades of Traefik and app deploys
do not take each other down; the two only share `infra-web` (traffic) and
`infra-db` (postgres, alpha/prod).

## Not tracked

- `.env` — secrets, one per server.
- `acme.json` and exported certs — runtime state (`/srv/data/traefik/`).
