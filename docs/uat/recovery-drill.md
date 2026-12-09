# Development recovery drill — 24 November 2026

Scope: synthetic, quiesced local Aluraya baseline. This is evidence for a development backup/restore helper, not acceptance of production RPO/RTO or populated clinical/file recovery.

## Execution and observed result

- Application container writers `aluraya-api-1` and `aluraya-worker-1` were stopped. No host writers used the source database during the checkpoint. The PostgreSQL, ClamAV and web containers were preserved.
- Backup began at `2026-11-23T18:26:55Z` (24 November 2026, 01:26:55 Asia/Jakarta). The bundle included a custom PostgreSQL dump with grants, private-file archive, and recovery `.env`/identity key material.
- A random test passphrase existed only in the orchestrating process. It was not logged or retained. AES-256-GCM encryption, archive checksum, decryption and expected-member validation succeeded.
- Restore completed successfully into the newly created database `aluraya_restore_20261123182658`. Existing databases, the active private-file volume and active `.env` were not overwritten.
- Migration history versions 1–5 were restored. Runtime role checks passed for both source and restored database: non-superuser, no CREATE database/schema/application objects, read-only migration/system metadata.
- Exact sample counts matched: source/restored users `0/0`, file metadata `0/0`, audit events `1/1`, migration records `5/5`.
- API and worker were restarted. API `/health/ready` and same-origin web proxy `/api/backend/system/status` returned ready. Web `/health` and login route were checked after recovery.

## Artifacts and limitations

The encrypted test archive is under the Git-ignored project backup directory `backups/20261123T182655Z/`. Its test passphrase was intentionally discarded after successful restore, so this archive is not a reusable recovery copy. The isolated restored database remains for inspection; no original database or backup was deleted.

The source contained no registered users or uploaded files. The helper verified the file archive structurally but did not restore or activate its contents in the live volume. This drill therefore proves baseline schema, grants, configuration encryption/decryption and sample data recovery only. A later populated-data drill must restore files into isolated storage, compare their hashes to restored metadata, start an isolated application, and verify authorized download plus denial after revoked access.

The helper requires `BACKUP_WRITERS_QUIESCED=1`, refuses running API/worker containers, and creates only a new `aluraya_restore_*` database. This acknowledgement does not itself stop host writers or provide a database write lock. WAL archiving/PITR, off-site copies, automatic scheduling, production key escrow, production RPO/RTO, and multi-node failure recovery remain outside this development drill.

Additional automated checks passed independently: authenticated backup round-trip; wrong-passphrase and tampered-archive rejection; existing-destination preservation; real PostgreSQL file scope/quarantine/revocation/integrity tests; real ClamAV clean-file and EICAR detection.
