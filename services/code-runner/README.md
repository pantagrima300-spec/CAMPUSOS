# code-runner

The isolated code-execution service for the **Coding Arena** (Phase 7). A separate Go program (standard library
only) that runs one student program per request inside a throwaway Docker container and reports what happened.
It does **not** judge: the API compares output against the test cases on the trusted side.

```
API worker ──HTTP + Bearer token──▶ code-runner ──docker run──▶ container (no network, read-only, limits)
```

## API

| Route | Purpose |
|---|---|
| `GET /healthz` | liveness (no auth) |
| `GET /v1/languages` | languages this runner can run (`python`, `javascript`) |
| `POST /v1/run` | `{language, source, stdin, time_limit_ms, memory_mb}` → `{status, stdout, stderr, exit_code, time_ms}` |

`status` is one of `ok`, `time_limit`, `memory_limit`, `output_limit`, `runtime_error`, `internal_error`.
`internal_error` means the sandbox itself failed; the API retries it instead of blaming the student.

## Configuration

`RUNNER_TOKEN` (required, 32+ characters), `RUNNER_ADDR` (default `127.0.0.1:8090`), `RUNNER_CONCURRENCY`
(default 2), `RUNNER_DOCKER_BIN`, `RUNNER_IMAGE_PYTHON`, `RUNNER_IMAGE_JAVASCRIPT`. Pull the images yourself first
(`python:3.12-alpine`, `node:22-alpine`); the runner never downloads anything.

```powershell
$env:RUNNER_TOKEN = "<32+ random characters>"
go run .
```

## What each run gets

`--network none`, memory and swap capped, `--cpus 1`, `--pids-limit 64`, `--cap-drop ALL`,
`no-new-privileges`, read-only root, `noexec` 16 MB `/tmp`, user `65534`, file-size and core-dump ulimits, no
volumes, no environment except the source. The source travels in an environment variable, never on a command line.
Output is capped (64 KiB stdout, 16 KiB stderr); the container is killed on overflow and removed after every run.

## Tests

```powershell
go test ./...                                   # unit tests, no Docker needed
$env:RUNNER_TEST_DOCKER = "1"; go test ./...    # real isolation tests (fork bomb, memory bomb, loop, no network, read-only fs, ...)
```

## Limits you should know about

- Python and JavaScript only. Compiled languages (C, C++, Java) need a two-step compile-then-run and are not supported.
- Access to a Docker socket is root-equivalent on that machine. Run this service on its own host or VM, bound to a
  private interface, behind the token. Docker alone is not a hardened multi-tenant boundary: a production
  deployment should add gVisor or a microVM runtime.
- Timing has roughly 10 ms resolution and includes interpreter start-up.
- One runner, a fixed concurrency; no autoscaling.
