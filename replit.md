# ErnestoNet Portal

Portal comercial e painel administrativo para operação local no MikroTik hEX E50UG.

## Run & Operate

- `go test ./backend/...`
- `go run ./backend`
- `pnpm run ernestonet:build:frontend`
- `pnpm run ernestonet:build:arm64`
- Default API port: `8080`
- Default SQLite: `/var/lib/ernestonet/ernestonet.db`

## Stack

- Go standard library
- SQLite via modernc.org/sqlite
- React/Vite portal
- pnpm workspaces retained for the frontend

## Where things live

_Populate as you build — short repo map plus pointers to the source-of-truth file for DB schema, API contracts, theme files, etc._

## Architecture decisions

_Populate as you build — non-obvious choices a reader couldn't infer from the code (3-5 bullets)._

## Product

_Describe the high-level user-facing capabilities of this app once they exist._

## User preferences

_Populate as you build — explicit user instructions worth remembering across sessions._

## Gotchas

_Populate as you build — sharp edges, "always run X before Y" rules._

## Pointers

- See the `pnpm-workspace` skill for workspace structure, TypeScript setup, and package details
