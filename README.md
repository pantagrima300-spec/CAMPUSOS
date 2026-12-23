# CampusOS

**Your university life. One intelligent workspace.**

CampusOS is a **student-first** productivity and learning platform for students of any university. The student brings
their own information (syllabus, notes, timetable, deadlines, permitted past papers); CampusOS organises it, helps them
act on it, and tracks their *personal* progress.

CampusOS is **not** a university ERP. It needs no university integration, SSO, API or administrator, and nothing in it is an
official institutional record. See [ADR 0001](docs/decisions/0001-student-first-workspace.md).

> **Status: Phase 2 (Academic Command Center) and Phase 1 (Identity) on API, web and mobile.** Students can register, sign in and set up a personal workspace
> (university, department, programme, semester). Academics (subjects, timetable, assignments, exams, self-tracked attendance) is
> built on the API, website and mobile app. The mobile screens are tested and bundle but have not been run on a device. Later modules do not exist yet. See [docs/implementation-status.md](docs/implementation-status.md).

## Modules (planned)

| Module | Phase |
| --- | --- |
| Identity and personal workspace | 1 |
| Academic Command Center (subjects, timetable, assignments, exams, self-tracked attendance) | 2 |
| Smart Study Planner (syllabus to topics to schedule) | 3 |
| Group Study Rooms (WebSockets, server-authoritative timer) | 4 (built) |
| AI Study Assistant (RAG over the student's own documents) | 5 (built) |
| PracticeLab (PYQ practice, Coding Arena, analytics, recommendations) | 6 to 8 |
| Placement Preparation and Opportunity Hub | 9 |
| Mobile completion, security review, production readiness | 10 |

## Architecture

```
React web (Vite)     React Native (Expo)
        \                  /
   packages/api-contracts (Zod schemas, shared types)
                |
      Go modular monolith (services/api)  ---->  code-runner (Phase 7, isolated)
                |
   PostgreSQL + pgvector     (later: Redis, S3-compatible storage)
```

Details: [docs/architecture.md](docs/architecture.md), [docs/data-model.md](docs/data-model.md), [docs/security.md](docs/security.md).

## Tech stack

Web: React, TypeScript, Vite, Tailwind CSS v4, React Router, TanStack Query. Mobile: React Native, Expo, TypeScript.
Backend: Go, chi, pgx, PostgreSQL 16 with pgvector. Shared contracts: Zod. CI: GitHub Actions.
React Hook Form is added in Phase 1 when the first forms arrive, rather than installed unused.

## Prerequisites

Go 1.27+, Node 24+ and npm 11+, Docker Desktop (for PostgreSQL), Git. For the phone app: the Expo Go app or an emulator.

## Local setup

```powershell
git clone <your repository url>
cd CAMPUSOS
copy .env.example .env        # then edit POSTGRES_PASSWORD
npm install
docker compose up -d db
```

### Run the backend

The API reads real environment variables (it does not parse `.env`). In PowerShell:

```powershell
cd services/api
$env:DATABASE_URL = "postgres://campusos:<your POSTGRES_PASSWORD>@localhost:5432/campusos?sslmode=disable"
$env:API_AUTO_MIGRATE = "true"
$env:JWT_SECRET = "<at least 32 random characters; see .env.example>"
go run ./cmd/api
```

If port 5432 is unavailable on your machine, set `POSTGRES_PORT` in `.env` (for example `55432`) and use that port in `DATABASE_URL`.

Check it: `curl http://localhost:8080/healthz` (liveness) and `curl http://localhost:8080/readyz` (checks the database).
Apply migrations only: `go run ./cmd/api -migrate`.

### Run the website

```powershell
npm run web:dev      # http://localhost:5173 (proxies /api to :8080)
```

### Run the mobile app

```powershell
$env:EXPO_PUBLIC_API_BASE_URL = "http://<your computer's LAN IP>:8080"
npm run mobile:start # scan the QR code with Expo Go
```

A physical phone cannot reach `localhost`. Use your computer's LAN IP, or `http://10.0.2.2:8080` in the Android emulator.

## Environment variables

See [.env.example](.env.example); every variable is documented there. Real secrets must never be committed.

## Tests

```powershell
cd services/api; go test ./... -race     # Go unit tests (PostgreSQL integration test needs TEST_DATABASE_URL)
npm run typecheck                        # all TypeScript workspaces
npm test                                 # web component tests and contract tests
npm run web:build
```

More in [docs/testing.md](docs/testing.md).

## Repository layout

```
apps/web  apps/mobile  services/api  services/code-runner  packages/api-contracts  docs  infra
```
