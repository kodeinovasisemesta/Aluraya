#!/usr/bin/env bash
# Restore to a newly created database only; never overwrite an active database.
set -euo pipefail
umask 077
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"
: "${BACKUP_PASSPHRASE:?Set BACKUP_PASSPHRASE to decrypt the selected backup}"
backup_dir=${1:?Pass a backup directory from make backup}
restore_db=${RESTORE_DATABASE_NAME:-aluraya_restore_check}
case "$restore_db" in aluraya_restore_[a-zA-Z0-9_]*) ;; *) printf '%s\n' 'Restore database must start with aluraya_restore_ and contain identifier characters only.' >&2; exit 1;; esac
case "$restore_db" in *[!a-zA-Z0-9_]*) printf '%s\n' 'Invalid restore database name.' >&2; exit 1;; esac
test -f "$backup_dir/backup.tar.enc" && test -f "$backup_dir/backup.sha256"
actual=$(openssl dgst -sha256 "$backup_dir/backup.tar.enc" | sed 's/^.*= //')
expected=$(tr -d '\r\n' < "$backup_dir/backup.sha256")
test "$actual" = "$expected" || { printf '%s\n' 'Encrypted backup checksum does not match.' >&2; exit 1; }
scratch=$(mktemp -d /tmp/aluraya-restore.XXXXXX)
cleanup() { rm -f "$scratch/backup.tar" "$scratch/database.dump" "$scratch/private-files.tar" "$scratch/recovery.env"; rmdir "$scratch"; }
trap cleanup EXIT HUP INT TERM
node deploy/backup-crypto.mjs decrypt "$backup_dir/backup.tar.enc" "$scratch/backup.tar"
members=$(tar -tf "$scratch/backup.tar")
test "$members" = "$(printf 'database.dump\nprivate-files.tar\nrecovery.env')" || { printf '%s\n' 'Unexpected backup archive members; refusing extraction.' >&2; exit 1; }
tar -xf "$scratch/backup.tar" -C "$scratch" database.dump private-files.tar recovery.env
tar -tf "$scratch/private-files.tar" > /dev/null
compose() { docker compose --env-file .env -f deploy/compose.yaml "$@"; }
live_db=$(compose exec -T db sh -c 'printf "%s" "$POSTGRES_DB"')
test "$restore_db" != "$live_db" || { printf '%s\n' 'Refusing to restore into the active database.' >&2; exit 1; }
compose exec -T db sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" createdb --username=postgres --owner=aluraya_migrator "$1"' _ "$restore_db"
compose --profile tools run --rm -T -e "PGDATABASE=$restore_db" backup pg_restore --no-owner --exit-on-error --dbname="$restore_db" < "$scratch/database.dump"
compose exec -T db sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql --username=postgres --dbname="$1" --set=ON_ERROR_STOP=1 --command="GRANT CONNECT ON DATABASE \"$1\" TO aluraya_runtime;"' _ "$restore_db"
compose --profile tools run --rm -T -e "PGDATABASE=$restore_db" backup psql --set=ON_ERROR_STOP=1 --command='SELECT version, name FROM platform.schema_migrations ORDER BY version;'
printf '%s\n' "Restored into separate database: $restore_db" 'Private-file archive and recovery configuration decrypted and validated; active file volume and .env were not overwritten.' 'The check database is kept for inspection. This is a development drill; validate file hashes and application access before using a restored instance.'
