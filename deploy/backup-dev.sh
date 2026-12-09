#!/usr/bin/env bash
# Offline development backup. The API/worker must be stopped before invocation.
set -euo pipefail
umask 077
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT"
: "${BACKUP_PASSPHRASE:?Set a strong BACKUP_PASSPHRASE for the encrypted development backup}"
: "${BACKUP_WRITERS_QUIESCED:?Stop every container/host writer, then set BACKUP_WRITERS_QUIESCED=1}"
test "$BACKUP_WRITERS_QUIESCED" = 1 || { printf '%s\n' 'Writers must be quiesced first.' >&2; exit 1; }
test -f .env || { printf '%s\n' 'Run make env first.' >&2; exit 1; }
compose() { docker compose --env-file .env -f deploy/compose.yaml "$@"; }
if [ -n "$(compose ps --status running --services api worker)" ]; then
  printf '%s\n' 'Stop api and worker before backing up, so database/files form one offline checkpoint.' >&2
  exit 1
fi
scratch=$(mktemp -d /tmp/aluraya-backup.XXXXXX)
cleanup() { rm -f "$scratch/database.dump" "$scratch/private-files.tar" "$scratch/recovery.env" "$scratch/backup.tar"; rmdir "$scratch"; }
trap cleanup EXIT HUP INT TERM
stamp=$(date -u +%Y%m%dT%H%M%SZ)
destination="$ROOT/backups/$stamp"
mkdir -p "$destination"
chmod 700 "$ROOT/backups" "$destination"
compose --profile tools run --rm -T backup pg_dump --format=custom --no-owner > "$scratch/database.dump"
compose --profile tools run --rm -T backup tar -C /data/files -cf - . > "$scratch/private-files.tar"
cp .env "$scratch/recovery.env"
tar -C "$scratch" -cf "$scratch/backup.tar" database.dump private-files.tar recovery.env
node deploy/backup-crypto.mjs encrypt "$scratch/backup.tar" "$destination/backup.tar.enc"
openssl dgst -sha256 "$destination/backup.tar.enc" | sed 's/^.*= //' > "$destination/backup.sha256"
printf '%s\n' "Created encrypted development backup: $destination" 'Store the passphrase separately. This offline backup is not production PITR/DR.'

