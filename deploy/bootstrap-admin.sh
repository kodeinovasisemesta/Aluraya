#!/usr/bin/env bash
set -euo pipefail
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"
: "${BOOTSTRAP_EMAIL:?Set BOOTSTRAP_EMAIL explicitly}"
: "${BOOTSTRAP_NAME:?Set BOOTSTRAP_NAME explicitly}"
: "${BOOTSTRAP_FACILITY_ID:?Set BOOTSTRAP_FACILITY_ID to a UUID explicitly}"
: "${BOOTSTRAP_UNIT_ID:?Set BOOTSTRAP_UNIT_ID to a UUID explicitly}"
if [ -z "${BOOTSTRAP_PASSWORD:-}" ]; then
  if [ ! -t 0 ]; then printf '%s\n' 'Set BOOTSTRAP_PASSWORD for noninteractive bootstrap; no default password exists.' >&2; exit 1; fi
  IFS= read -r -s -p 'Initial administrator password: ' BOOTSTRAP_PASSWORD
  printf '\n'
  test -n "$BOOTSTRAP_PASSWORD" || { printf '%s\n' 'Password must not be empty.' >&2; exit 1; }
fi
trap 'unset BOOTSTRAP_PASSWORD' EXIT HUP INT TERM
export BOOTSTRAP_EMAIL BOOTSTRAP_PASSWORD BOOTSTRAP_NAME BOOTSTRAP_FACILITY_ID BOOTSTRAP_UNIT_ID
docker compose --env-file .env -f deploy/compose.yaml run --rm --no-deps \
  -e BOOTSTRAP_EMAIL -e BOOTSTRAP_PASSWORD -e BOOTSTRAP_NAME \
  -e BOOTSTRAP_FACILITY_ID -e BOOTSTRAP_UNIT_ID api /app/bootstrap
