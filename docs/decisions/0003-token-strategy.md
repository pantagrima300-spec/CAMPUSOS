# ADR 0003: Short-lived JWT access tokens with rotating opaque refresh tokens

Status: accepted

## Decision

- **Access token:** HS256 JWT, 15 minutes, only `sub`, `iss`, `iat`, `exp`. Verified with an explicit algorithm allow-list, issuer and
  required expiry. Held in memory by the website and in secure storage by mobile.
- **Refresh token:** 256-bit random opaque value, stored only as a SHA-256 hash, 30 days, rotated on every use and grouped in a
  *family* per login. Presenting an already-rotated token revokes the family (theft response). A 10 second grace window ignores
  the race of two tabs refreshing together; it rejects the second request without revoking.
- **Web transport:** HttpOnly + SameSite=Strict cookie scoped to `/api/v1/auth`, and the endpoint additionally requires the
  `X-Client: web` header (forces a CORS preflight cross-site). Mobile receives the token in the response body.
- **Passwords:** Argon2id (19 MiB, t=2, p=1) in PHC format; length-only policy (10 to 128), per NIST SP 800-63B. Unknown email
  and wrong password return the same error, and the unknown-email path performs a dummy hash to equalise timing.

## Trade-offs and known gaps

- HS256 with one shared secret is fine for a single service; move to asymmetric keys if other services must verify tokens.
- Access tokens cannot be revoked before expiry (up to 15 minutes after logout or account deletion). Acceptable for this app.
- Registration returns `409` for an existing email, which reveals that an address is registered. The alternative (email
  verification flow) needs an email service and is deferred.
- No per-account lockout or email verification or password reset yet; only per-IP rate limiting. Password reset needs email and is
  scheduled with Phase 10 hardening.
