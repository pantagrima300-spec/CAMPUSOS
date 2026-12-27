# infra

Production-style deployment files. The local development stack is `docker-compose.yml` in the repository root.

| File | Purpose |
| --- | --- |
| `docker-compose.prod.yml` | Single-machine production stack: PostgreSQL, the API and the nginx `web` image |
| `nginx.conf` | nginx configuration template for the `web` image (serves the web build, proxies `/api/`) |
| `prod.env.example` | Environment variable template for the production stack (copy it, fill in real values, never commit them) |

The Render free-plan Blueprint is `render.yaml` in the repository root. Setup steps for Coolify, Render and Railway, backups,
rollback and known gaps are in [`docs/deployment.md`](../docs/deployment.md).
