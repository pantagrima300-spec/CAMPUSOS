# Running CampusOS on your computer (demo)

One command starts everything on one Windows PC: PostgreSQL in Docker, the Go API and the website.
This is for demos, reviews and development. It is **not** a deployment (see [deployment.md](deployment.md) for that).

## Before you start (once)

- Docker Desktop installed **and running**, Go 1.27+, Node 24+ with npm.
- That is all: the first run installs npm packages and creates `.env` with fresh random secrets if you have none
  (`.env` stays on your computer and is ignored by git; the script never prints the secrets).

## Start and stop

```powershell
scripts\demo.ps1          # builds the API, starts database + API + website, prints the addresses
scripts\demo-stop.ps1     # stops the website and API (the database container keeps running)
scripts\demo-stop.ps1 -StopDb   # also stops the database (data is kept in its Docker volume)
```

If PowerShell refuses to run scripts: `powershell -ExecutionPolicy Bypass -File scripts\demo.ps1`.

Default addresses: website **http://localhost:5180**, API http://localhost:8081. Another program on those ports?
`scripts\demo.ps1 -ApiPort 8082 -WebPort 5190`. Running it again while the demo is up just prints the addresses.
Logs: `.demo\api.log`, `.demo\api.err.log`, `.demo\web.log`.

The script only stops processes it started (it remembers their ids in `.demo\`). It leaves any other Vite or API
process alone.

## What to show

1. Sign up (a throw-away address such as `demo@example.test` and a password you choose), pick or add your university.
2. Academics: add subjects, a timetable slot, an assignment, an exam.
3. Planner, PracticeLab, Rooms, Insights, Knowledge Graph: each page works on what *you* enter. Nothing is an official
   university record, and the demo has no sample data, so an empty page is normal until you add something.
4. Assistant: upload a short notes file under *Documents* and ask about it. **Without `AI_API_KEY` in `.env` the
   assistant says it cannot answer** (upload, search and keyword retrieval still work). Nothing is faked. If you add a
   key, it goes in `.env` only, never in chat or in the repository; document text is then sent to the provider, which is
   why the app asks for consent first.
5. Code runner (Coding Arena) needs the separate runner service (`RUNNER_URL`); without it problems can be written
   but not run.

## Troubleshooting

| Symptom | Fix |
|---|---|
| "Docker is not running" | Start Docker Desktop, wait for "running", run again |
| "Port ... is already in use" | Choose other ports (above), or stop the program that holds it |
| Database does not become ready | `docker compose logs db`; a changed `POSTGRES_PASSWORD` in `.env` does not change an existing database volume |
| API does not become ready | read `.demo\api.err.log` (usually a bad value in `.env`) |
| "Found another Vite dev process" | already handled: the script starts the demo site with `--bypass-lock` on its own port |
| Reset the database completely | `scripts\demo-stop.ps1 -StopDb`, then `docker compose down -v` (**deletes the demo data**) |

## Checked

Start, "already running", stop and the health check through the website's proxy were run on the author's Windows PC
(Docker Desktop, 2026-12-24). The script has not been run on a machine other than that one.
