# Kosh

A personal knowledge base: write markdown notes, link them, and build a graph of connected ideas.

## Layout
| Path | What |
|---|---|
| `api/` | OpenAPI contract, the source of truth between frontend and backend |
| `backend/` | Go or Rust JSON API (Postgres) |
| `frontend/` | React + Vite + TypeScript SPA (CodeMirror 6 editor) |
| `docs/` | Decisions and architecture notes |

## Prerequisites
- [Task](https://taskfile.dev) (`winget install Task.Task`)
- Docker (local Postgres)
- Node 22+ (frontend and contract tooling)
- Go or Rust toolchain, depending on the backend

## Quick start
```
task            # list all tasks
task db:up      # local Postgres
task mock       # mock API from the spec on :4010
task dev        # backend + frontend (once they exist)
```

## Environments
| | URL |
|---|---|
| Frontend | https://kosh.arnabsantra.dev |
| API | https://kosh-api.arnabsantra.dev |

Pushing to `main` deploys both. Frontend runs on Cloudflare, backend on Render, database on Supabase.

See `docs/decisions.md` for why, and `AGENTS.md` for contribution rules.
