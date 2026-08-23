# Config Version Resolver

A pure-backend API service that resolves versioned configuration package
dependencies and detects conflicts before a release. It accepts a manifest of
packages (name, semantic version, and dependency constraints), deterministically
locks versions, and reports incompatible constraints when they cannot coexist.

## Features

- Semantic version parsing and comparison (build metadata ignored, prerelease lower than release).
- Constraint parsing and normalization for `>=`, `<=`, `>`, `<`, `=` and comma-separated conjunctions.
- Dependency resolution with conflict detection and deterministic ordering.
- Idempotent, reproducible results keyed by SHA-256 input hash.
- SQLite persistence (WAL mode) with audit logging for every mutation.
- Lock file export and import validation (`format: 1`, deterministic byte output).
- Dependency graph endpoint (nodes + edges) for front-end rendering.
- Diff endpoint comparing the locked results of two resolved requests.
- Approval workflow: a RESOLVED request can be reviewed and approved/rejected.
- Optional webhook notification on terminal states (`WEBHOOK_URL`).
- REST API plus an embedded, operable web front end.

## API

| Method | Path | Description |
| ------ | ---- | ----------- |
| POST | `/api/v1/parses` | Submit a manifest of packages. |
| GET  | `/api/v1/parses/{id}` | Query parse status. |
| GET  | `/api/v1/parses/{id}/result` | Locked results (RESOLVED only). |
| GET  | `/api/v1/parses/{id}/conflicts` | Conflict details (CONFLICTED only). |
| GET  | `/api/v1/parses/{id}/audit` | Audit trail for a request. |
| GET  | `/api/v1/parses/{id}/lockfile` | Export deterministic lock file. |
| POST | `/api/v1/parses/{id}/lockfile` | Validate an imported lock file. |
| GET  | `/api/v1/parses/{id}/graph` | Dependency graph nodes/edges (RESOLVED only). |
| GET  | `/api/v1/parses/{left}/diff/{right}` | Diff two resolved request results. |
| POST | `/api/v1/parses/{id}/approval` | Open an approval review (RESOLVED only). |
| GET  | `/api/v1/parses/{id}/approval` | Latest approval for a request. |
| POST | `/api/v1/approvals/{id}/approve` | Approve a pending review. |
| POST | `/api/v1/approvals/{id}/reject` | Reject a pending review. |
| GET  | `/api/v1/parses?page=&size=&status=` | Paginated history. |
| GET  | `/healthz` | Health check (`{"status":"ok"}`). |

### Example

```bash
curl -X POST http://localhost:8080/api/v1/parses \
  -H 'Content-Type: application/json' \
  -d '{"packages":[{"name":"app","version":"1.0.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}'
```

## Build & Run

```bash
go build ./...
go test -count=1 ./...
go run ./cmd/server
```

Environment variables:

- `PORT` (default `8080`)
- `SQLITE_PATH` (default `resolver.db`)
- `WEBHOOK_URL` (optional; when set, terminal-state events are posted here)

## Docker

Multi-arch image for `linux/amd64` and `linux/arm64`, exposing port 8080:

```bash
docker build --platform linux/amd64 -t resolver .
docker build --platform linux/arm64 -t resolver .
docker run -p 8080:8080 resolver
```

## Smoke Test

```bash
bash scripts/smoke_test.sh
```

The script starts the server against a temporary SQLite database, exercises
health, submission, resolution, idempotency, conflict and validation paths, then
cleans up via `trap`.

## Front End

The service embeds a minimal web UI (submit, history, detail, health) served
from `/`. It calls the Go API with `fetch`.
