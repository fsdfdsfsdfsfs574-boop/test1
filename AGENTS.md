# Repository Guidelines

## Project Scope

This repository contains independent backend and frontend applications. Follow
the nearest `AGENTS.md` when working in either directory:

- `backend/AGENTS.md` — Go service rules.
- `frontend/AGENTS.md` — Next.js application rules.

Keep changes scoped to one application unless an API contract, configuration
change, or feature explicitly requires work in both. When an interface changes,
update both sides and document the compatibility impact in the pull request.

## Commit & Pull Request Guidelines

This checkout does not include Git history, so use concise imperative commits,
for example `feat: add uptime check endpoint` or `fix: handle empty monitor URL`.
Keep commits focused. Pull requests should explain the change and validation,
link the relevant issue when available, and include screenshots for visual
changes. Call out configuration, migration, or API-contract changes explicitly.

## Configuration & Security

Never commit secrets or environment-specific credentials. Document required
environment variables in the relevant application README or a checked-in example
configuration file.
