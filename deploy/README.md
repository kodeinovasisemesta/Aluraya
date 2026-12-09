# Local infrastructure and recovery

This stack contains synthetic development configuration. It does not configure a production SLA, off-site backups, WAL/PITR, TLS ingress, or external healthcare credentials.

## Start and verify

1. Run `make env`. The generator creates a private `.env` and a random 32-byte identity encryption key without printing it. Existing keys are preserved.
2. Run `make up`; or `make db`, `make migrate` when developing Go/Next.js on the host.
3. Open the web app at `http://localhost:3100`; API is on `127.0.0.1:8080`, PostgreSQL on `127.0.0.1:5440`. Existing applications using port 3000 are unaffected.
4. Run `make db-check` to verify runtime DDL restrictions. Run `make check-integration` for PostgreSQL-backed Go tests; it creates/migrates `aluraya_test` without deleting existing data and loads the test URL from `.env`. Mutating integration tests refuse ordinary database names. `make check` runs the general lint/build/unit checks; database tests skip unless `TEST_DATABASE_URL` is exported.
5. ClamAV runs on loopback port 3310. Its first startup may take several minutes. Uploads remain inaccessible when the scanner is unavailable; the core API can still run.

The PostgreSQL bootstrap superuser is used only to provision roles/databases. Schema migrations use `aluraya_migrator`; API/worker use `aluraya_runtime`. Do not run `AutoMigrate` or give runtime CREATE rights. Initialization scripts affect a fresh PostgreSQL volume only; editing the password in `.env` does not rotate an existing role automatically.

`make down` stops the stack and preserves volumes. No destructive reset target is provided.

## Initial administrator

Set `BOOTSTRAP_EMAIL`, `BOOTSTRAP_NAME`, `BOOTSTRAP_FACILITY_ID`, and `BOOTSTRAP_UNIT_ID`, then run `make bootstrap-admin`. The password is prompted without echo if not supplied as `BOOTSTRAP_PASSWORD` for automation. There is no default administrator credential. Facility/unit identifiers are explicit UUIDs for the development scope; operational master data and clinical privileges are separate later stages. Complete administrator MFA enrollment after first login.

## Encrypted offline development backup

Stop every API/worker process that can write this database or file volume, including host development servers. For the container stack use `docker compose --env-file .env -f deploy/compose.yaml stop api worker`.

Set a strong `BACKUP_PASSPHRASE` of at least 16 characters through a secure environment input, then run `BACKUP_WRITERS_QUIESCED=1 make backup`. Keep the passphrase separately from the archive. The helper refuses running API/worker containers, but the operator must also stop host writers; the acknowledgement is not a database write lock.

The bundle includes a PostgreSQL custom-format dump with grants, the private-file volume archive, and recovery configuration/key material from `.env`. It uses AES-256-GCM with PBKDF2-HMAC-SHA256 (600,000 iterations), a random salt/nonce, authenticated header and authentication tag. Only the encrypted bundle/checksum remain in `backups/<UTC timestamp>/`; plaintext scratch files are removed. Backup directories are private and Git-ignored. Do not upload them to public storage.

Run `make restore-check BACKUP_DIR=/absolute/path/to/backups/<timestamp>` with the same passphrase. The helper verifies/decrypts the bundle, refuses unexpected members, creates a new database named `aluraya_restore_check` by default, and fails if that database already exists. `RESTORE_DATABASE_NAME` may choose another new `aluraya_restore_*` identifier. It never overwrites the live database, active file volume or `.env`.

The check database is intentionally retained for inspection. The helper validates the file archive without activating its contents; verify file hashes and application access in an isolated restored instance before considering a real recovery accepted. A baseline drill with no uploaded files proves only schema/configuration recovery, not recovery of populated file storage. This helper is not continuous backup, point-in-time recovery or production disaster recovery.

Restart only the application's own stopped containers with `docker compose --env-file .env -f deploy/compose.yaml start api worker` after the offline checkpoint is finished.

