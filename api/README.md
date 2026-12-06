# API contract

`openapi.yaml` is the single source of truth for frontend and backend.

- Lint: `task api:lint`
- Mock server: `task mock` (http://localhost:4010)
- Generate clients/stubs: `task gen`
  - frontend: `openapi-typescript` or `orval` into `frontend/src/api/`
  - backend: `oapi-codegen` (Go) or an OpenAPI generator (Rust)

Spec changes go in their own PR and merge before dependent code.
