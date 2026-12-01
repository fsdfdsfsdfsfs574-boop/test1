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

## GitHub Flow

- Before starting each task, create a separate branch from the current default branch; do not work directly in `main` or another shared branch.
- Name task branches using the type and a concise transliterated feature or fix name: `feat/<transliterated-name>` for new functionality and `fix/<transliterated-name>` for bug fixes.
- Use lowercase Latin characters, separate words with hyphens, and avoid spaces, punctuation, and Cyrillic characters in branch names.

## Pull Requests

- Create pull requests from the task branch into `main`; never open them from `main`.
- Use a Conventional Commits title, for example `feat: add monitor management` or `fix: reject private monitor targets`.
- Before opening a pull request, inspect `git diff main...HEAD`, confirm that unrelated working-tree changes are not included, and run the relevant backend and frontend checks.
- Commit related changes in focused Conventional Commits. Do not commit secrets, local environment files, generated build artifacts, or dependency caches.
- Push the task branch and create the pull request with a body containing: summary, detailed changes by application, API/configuration/migration impact, security considerations, validation commands/results, and any known limitations.
- Include screenshots for visual changes and link the issue when one exists. Explicitly call out backward-incompatible API or configuration changes.
- Use `gh pr create --base main --head <branch> --title "<conventional-title>" --body-file <file>` when GitHub CLI is available. If authentication, network access, or repository permissions prevent creation, report the exact blocker and provide the prepared title/body and push command.
- Do not merge the pull request unless the user explicitly requests merging.

## Configuration & Security

Never commit secrets or environment-specific credentials. Document required
environment variables in the relevant application README or a checked-in example
configuration file.
