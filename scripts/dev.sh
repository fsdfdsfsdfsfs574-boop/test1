#!/usr/bin/env bash

set -euo pipefail

project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
backend_env="$project_root/backend/.env"

if [[ ! -f "$backend_env" ]]; then
  printf 'Missing %s. Copy backend/.env.example and configure it first.\n' "$backend_env" >&2
  exit 1
fi

if ! command -v go >/dev/null 2>&1; then
  printf 'Go is required to start the backend.\n' >&2
  exit 1
fi

if ! command -v npm >/dev/null 2>&1; then
  printf 'npm is required to start the frontend.\n' >&2
  exit 1
fi

if ! command -v setsid >/dev/null 2>&1; then
  printf 'setsid is required to manage the backend and frontend processes.\n' >&2
  exit 1
fi

set -a
# shellcheck disable=SC1090
source "$backend_env"
set +a

backend_pid=""
frontend_pid=""

cleanup() {
  local status=$?

  trap - EXIT INT TERM
  [[ -n "$backend_pid" ]] && kill -TERM -- "-$backend_pid" 2>/dev/null || true
  [[ -n "$frontend_pid" ]] && kill -TERM -- "-$frontend_pid" 2>/dev/null || true
  [[ -n "$backend_pid" ]] && wait "$backend_pid" 2>/dev/null || true
  [[ -n "$frontend_pid" ]] && wait "$frontend_pid" 2>/dev/null || true

  exit "$status"
}

trap cleanup EXIT INT TERM

printf 'Applying database migrations...\n'
(cd "$project_root/backend" && go run ./cmd/migrate up)

setsid bash -c 'cd "$1" && exec go run ./cmd/server' _ "$project_root/backend" &
backend_pid=$!

setsid bash -c 'cd "$1" && exec npm run dev' _ "$project_root/frontend" &
frontend_pid=$!

printf 'Backend:  http://localhost:8080\n'
printf 'Frontend: http://localhost:3000\n'
printf 'Press Ctrl+C to stop both services.\n'

wait -n "$backend_pid" "$frontend_pid"
