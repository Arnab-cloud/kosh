# Frontend

React + Vite + TypeScript SPA. Static build, no server-side JS.

## Run it
```
task frontend:install   # npm ci
task frontend:dev       # http://localhost:5173
```
Copy `.env.example` to `.env` if the API is not on `http://localhost:8080`.
On first load the app asks for the API token (`KOSH_API_TOKEN` on the backend) and keeps it in `localStorage`.
It is not baked into the bundle, so the deployed site contains no secrets.

## Environment variables
| Name | Purpose |
|---|---|
| `VITE_API_URL` | API base URL (default `http://localhost:8080`; local mock: `http://localhost:4010`) |

## Layout
| Path | What |
|---|---|
| `src/api/schema.d.ts` | **Generated** from `../api/openapi.yaml` by `task frontend:gen`. Do not edit. |
| `src/api/client.ts` | Typed `fetch` wrapper: bearer token, RFC 9457 errors, 70 s timeout, cold-start signal |
| `src/lib/autosave.ts` | Autosave state machine (15 s, only when dirty, one save in flight). No React. |
| `src/editor/editor.ts` | CodeMirror 6 setup. No React. Lazy-loaded, since only editing needs it. |
| `src/lib/recent.ts` | "Recent" notes: id, title and last-opened time in `localStorage` (this browser only, max 12) |
| `src/notes/` | Debounced search hook and the single-note loader |
| `src/components/` | Thin React shell: landing page, read view, editor view, token gate |

## Using it
The landing page (`/`) has a search box, a **New note** button and your recently opened notes.
On a fresh browser, where nothing has been opened yet, it shows the latest notes from the API instead.
Search is by title; `↑`/`↓` then `Enter` opens a result, `Esc` clears.

| | |
|---|---|
| `Ctrl/Cmd+K` | Go to search (from anywhere) |
| `Ctrl/Cmd+E` | Toggle edit / read |
| `Ctrl/Cmd+S` | Save now (autosave also runs every 15 s while there are unsaved changes, and when you leave) |

## Rules
- API types come from `../api/openapi.yaml` via `task gen`. Do not hand-write them.
- Editor, link parser, and graph stay framework-agnostic modules; React is a thin shell.
- Autosave behavior follows the contract notes: 15 s, only when dirty, serialized saves.
- SPA fallback for Cloudflare lives in `public/_redirects`.

## Not yet
Delete (the API has no `DELETE`), live-preview decorations in the editor, `[[links]]`, graph view.
