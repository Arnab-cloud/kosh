# Rules for contributors (humans and agents)

1. **Contract first.** `api/openapi.yaml` is the interface. If an endpoint, field, or error changes, change the spec in its own small PR (`api:` prefix) and merge it BEFORE the code that depends on it.
2. **Stay in your lane.** Backend work touches only `backend/`, frontend work only `frontend/`. Never hand-edit the other side's folder.
3. **Never hand-edit generated code.** Change the spec and run `task gen`. On a merge conflict in generated files, rerun `task gen` instead of merging by hand.
4. **Task names are a contract.** `backend/Taskfile.yml` and `frontend/Taskfile.yml` must each define `dev`, `build`, `test`, `lint`, `gen`.
5. **Frontend works against the mock** (`task mock`) until the backend endpoint exists.
6. **Secrets never get committed.** Add new variables to the folder's `.env.example` with dummy values.
7. **Branches and commits:** short-lived branches `be/<topic>`, `fe/<topic>`, `api/<topic>`. Commit prefixes `be:`, `fe:`, `api:`, `docs:`, `ci:`.
8. **Small PRs into `main`.** `main` always deploys, so it must stay green.
9. The schema lives in `backend/migrations/` as forward-only SQL files. Never edit a migration that has been merged.
