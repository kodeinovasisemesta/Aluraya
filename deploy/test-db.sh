#!/usr/bin/env bash
set -euo pipefail
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"
test_db=${TEST_DATABASE_NAME:-aluraya_test}
case "$test_db" in *_test) ;; *) printf '%s\n' 'Test database name must end with _test.' >&2; exit 1;; esac
case "$test_db" in *[!a-zA-Z0-9_]*) printf '%s\n' 'Test database name must contain identifier characters only.' >&2; exit 1;; esac
compose() { docker compose --env-file .env -f deploy/compose.yaml "$@"; }
compose exec -T db psql --username=postgres --dbname=postgres --set=ON_ERROR_STOP=1 --set=test_db="$test_db" <<'SQL'
SELECT format('CREATE DATABASE %I OWNER postgres', :'test_db') WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname=:'test_db')
\gexec
SQL
compose exec -T db sh -c 'psql --username=postgres --dbname="$1" --set=ON_ERROR_STOP=1 --set=db_name="$1" --set=migrator_password="$POSTGRES_MIGRATOR_PASSWORD" --set=runtime_password="$POSTGRES_RUNTIME_PASSWORD" --file=/opt/aluraya/init.sql' _ "$test_db"
TEST_DATABASE_NAME="$test_db" node --env-file=.env --input-type=module <<'NODE'
import { spawnSync } from 'node:child_process';
const url = new URL(process.env.MIGRATOR_DATABASE_URL);
url.pathname = '/' + process.env.TEST_DATABASE_NAME;
const result = spawnSync('go', ['run', './cmd/migrate'], { cwd: 'backend', env: { ...process.env, DATABASE_URL: url.toString(), MIGRATIONS_DIR: '../migrations' }, stdio: 'inherit' });
process.exit(result.status ?? 1);
NODE
printf '%s\n' "Prepared dedicated test database: $test_db. Existing test data was preserved."

