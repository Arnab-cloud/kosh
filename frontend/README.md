# Frontend

React + Vite + TypeScript SPA. Static build, no server-side JS.

## To be filled in
- Vite scaffold, `Taskfile.yml` (`dev`, `build`, `test`, `lint`, `gen`)
- `.env.example`

## Environment variables
| Name | Purpose |
|---|---|
| `VITE_API_URL` | API base URL (local mock: `http://localhost:4010`) |

## Rules
- API types come from `../api/openapi.yaml` via `task gen`. Do not hand-write them.
- Editor, link parser, and graph stay framework-agnostic modules; React is a thin shell.
- Autosave behavior follows the contract notes: 15 s, only when dirty, serialized saves.
