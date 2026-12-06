# Backend

Go or Rust JSON API implementing `../api/openapi.yaml`.

## To be filled in
- Project scaffold, `Dockerfile`, `Taskfile.yml` (`dev`, `build`, `test`, `lint`, `gen`)
- `migrations/` (forward-only SQL; tool: goose / sqlx / dbmate)
- `.env.example`

## Environment variables
| Name | Purpose |
|---|---|
| `PORT` | Listen port (default 8080) |
| `DATABASE_URL` | Postgres connection string (local: `postgres://kosh:kosh@localhost:5432/kosh`) |
| `KOSH_API_TOKEN` | Bearer token the API accepts |
| `CORS_ALLOWED_ORIGIN` | Exact frontend origin |

## Rules
- Implements the contract exactly. Needed changes go through `api/` first.
- `/healthz` must run a trivial DB query.
- Free host: the app must start fast and listen on `$PORT`.
