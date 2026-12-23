# ADR 0002: Go modular monolith, shared Zod contracts, npm workspaces

Status: accepted

- **Go + chi + pgx** with hand-written SQL: small dependency surface, explicit queries, easy to reason about for isolation.
- **Own migration runner** (about 100 lines, embedded SQL, advisory lock, one transaction per migration) instead of a
  third-party tool. Forward-only. Revisit if down-migrations or squashing become necessary.
- **npm workspaces** with `packages/api-contracts` consumed from TypeScript source by both clients, so a contract change is a
  type error everywhere at once.
- **Tailwind v4 tokens** in CSS for web, mirrored in `apps/mobile/src/theme.ts`. Sharing generated tokens is deferred until the
  duplication causes a real problem.
- **Deferred dependencies:** React Hook Form, native navigation, secure storage and push notifications are installed in the
  phase that first uses them.
- **Go version:** the repository targets the Go toolchain installed at the time (1.27); CI reads it from `go.mod`.
