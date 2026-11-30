# Frontend Guidelines

## Structure

This is a Next.js 16+ application using the App Router. Add routes and layouts
under `src/app/`, shared UI components under `src/components/`, and common
client-side utilities under `src/lib/`. Put static files in `public/`.

Keep route-specific code near its route. Move a component to `src/components/`
only when it is reused or clearly shared across routes.

## Commands

Run commands from `frontend/`:

- `npm install` installs the locked dependencies.
- `npm run dev` starts the Next.js development server.
- `npm run lint` runs ESLint across the application.
- `npm run build` creates a production build and validates Next.js integration.
- `npm run start` serves a completed production build.

Run `npm run lint` and `npm run build` before opening a pull request.

## Style & Naming

Follow the configured ESLint and Next.js rules. Use `PascalCase` for React
components and their files, such as `StatusCard.tsx`; use `camelCase` for
functions, hooks, variables, and utilities. Name hooks with a `use` prefix, for
example `useMonitorStatus`.

Prefer focused, composable components and avoid duplicating API or display logic
across routes. Keep types close to the code they serve until they become shared.

## Testing & Configuration

No frontend test runner is configured yet. For every change, run lint and a
production build. Introduce a test framework and scripts alongside non-trivial
client logic, and place tests next to the tested module or component.

Never commit credentials or local environment files. Document required public
environment variables in `README.md` and use the `NEXT_PUBLIC_` prefix only for
values that are safe to expose to browsers.

<!-- BEGIN:nextjs-agent-rules -->

## This is NOT the Next.js you know

This version has breaking changes — APIs, conventions, and file structure may all differ from your training data. Read the relevant guide in `node_modules/next/dist/docs/` (resolved from this file's directory; in monorepos the `next` package may not be visible from the repo root) before writing any code. Heed deprecation notices.

This block is written and re-added by `next dev` — verify at `node_modules/next/dist/server/lib/generate-agent-files.js`. Removing it from a diff only re-creates the uncommitted change; committing it with your work keeps the tree clean.

<!-- END:nextjs-agent-rules -->
