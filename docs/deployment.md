# Deployment guide

Not yet defined. Phase 10 delivers production configuration, backups, monitoring and a security review.

For now: `services/api/Dockerfile` builds a static, non-root image; run migrations as a separate step with
`api -migrate` rather than `API_AUTO_MIGRATE=true`; keep `CAMPUSOS_ENV=production` so wildcard CORS is refused; supply secrets
through the host's secret manager, never through the repository.
