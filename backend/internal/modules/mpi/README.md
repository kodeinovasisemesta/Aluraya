# MPI T04 core contract

The MPI owns patient identity within one facility. Patient UUIDs and generated MRNs are stable references. NIK is optional and never the primary key. Unknown/temporary identities and infants can be registered without a date of birth or external identifier. Matching produces review candidates and never merges automatically.

All routes are under `/api/v1/mpi` (the frontend uses `/api/backend/mpi`). Initial permissions `mpi.read`, `mpi.write`, `mpi.review`, `mpi.merge` and `mpi.recover` belong to administrators only. Clinician/viewer platform roles do not inherit unrestricted MPI access. The shared identity middleware enforces session, facility scope, MFA, Origin and CSRF; POST searches also require CSRF. Identity data in response bodies is `private, no-store`.

## Core endpoints

| Method/path | Input | Response |
| --- | --- | --- |
| POST `/patients` | `PatientInput`; optional `Idempotency-Key` header | 201 `{patient}`; same key/payload replay 200 `{patient}` with `Idempotency-Replayed: true`; changed payload 409 |
| POST `/patients/search` | `SearchInput` | `{items: Patient[],limit,offset,has_more}` |
| POST `/patients/matches` | `SearchInput` | `{candidates:[{patient,score,reasons}],limit,score_kind:"heuristic",auto_merge:false,source_limit:500,truncated}` |
| GET `/patients/{id}` | Patient UUID | `{patient,canonical_patient,redirected,alias_chain}` |
| POST `/patients/resolve` | Exactly one `{patient_id}` or `{mrn}` | Same resolved envelope; old UUID/MRN remains addressable |
| POST `/patients/{id}/corrections` | `{version,reason,verification_source,evidence_note?,patch}` | 201 `{correction}` |
| GET `/patients/{id}/corrections` | `limit`, `offset`, optional `status` | `{items:Correction[],limit,offset}` |
| GET `/corrections` | Same query, facility-wide review queue | Same list envelope |
| GET `/corrections/{id}` | Correction UUID | `{correction}` |
| POST `/corrections/{id}/approve` | `{version,note?}` | `{correction,patient}` |
| POST `/corrections/{id}/reject` | `{version,note}`; note 5–500 characters | `{correction,patient}` |
| GET `/patients/{id}/snapshots` | `limit`, `offset` | `{items:Snapshot[],limit,offset}` newest version first |

Unknown JSON fields, invalid types, out-of-scope references and invalid dates are rejected. Errors use `{error:{code,message}}`; validation 422, scope object not found 404, stale version/claimed identifier/conflicting state 409, independent-review violation 403. List limits are 1–100 and offsets 0–100000.

`PatientInput` is exported in `model.go` and mirrored by `contracts/openapi/t04-core.yaml`. Required fields are `name` (2–200 characters) and `sex` (`male|female|other|unknown`). Optional fields:

- `birth_date`: `YYYY-MM-DD` or null, not after the current Asia/Jakarta day; exact date text is returned after PostgreSQL loading.
- `identity_status`: `temporary|unverified|verified`, default unverified; `identity_kind`: `known|unknown|infant`, default known. Unknown identities require temporary status. `infant_of_patient_id` is an optional same-facility patient UUID for infant identities.
- `phone` (max 40), `email` (max 254), `address` (max 2000).
- `verification_source`: `document_seen|patient_statement|referral_document|unknown` (default unknown); `evidence_note` max 500. Verified status requires a non-unknown source and a note of at least five characters. Server records `verified_by` and `verified_at`; this attestation is not external document validation.
- `identifiers`: at most 20 `{system,value}` records. System is normalized to lowercase; value is trimmed and case/whitespace normalized for claim comparison. `nik` requires 16 digits. A current claim is unique by facility/system/normalized value; removed claims retain inactive historical rows.
- `related_people`: at most 20 `{name,relationship,related_patient_id?,phone?,email?,evidence_type,evidence_reference,valid_from?,valid_until?}`. Patient links must resolve inside the facility; intervals use RFC3339 and exclusive ends. `valid_from` defaults to server time. `evidence_reference` is a note/reference, not a verified file attachment. A family/guardian relationship grants no portal access or consent.

`Patient` adds `id`, `facility_id`, server-generated `mrn`, `status:active|merged`, `merged_into`, `version`, creator/updater/timestamps, verified attribution and hydrated current identifier/related-person arrays with UUIDs. Optional `matched_aliases:[{id,mrn}]` describes old rows that matched a search; the result identity is canonical.

`SearchInput` permits `query` (name/MRN contains or normalized phone), exact `mrn`, partial `name`, exact `birth_date`, `sex`, normalized exact `phone`, `identifier:{system,value}` or `identifiers:[]`, `limit`, `offset` and `exclude_patient_id` for matching. Empty criteria or sex alone are rejected; query/name require two characters. Search combines supplied filters with AND. Input is carried in POST bodies so identifiers do not appear in query URLs or telemetry. Wildcards in user search text are treated literally.

Matching considers any supplied attribute and sorts deterministically by score then canonical UUID. Exact identifier/MRN hits are selected before broad matches, so common names cannot hide them behind the source cap. Exact identifier/MRN adds 100, exact name 40, partial name 20, date of birth 30, phone 20 and agreeing known sex 5. Scores are heuristics, not probabilities. At most 500 source identities are scored; `truncated` warns when more exist. Source search pagination precedes alias deduplication, so a response can contain fewer canonical rows than its source limit; `has_more` controls continuation.

## Corrections, versions and provenance

`CorrectionInput.version` is the patient's current version; the resulting correction has its own `version`, beginning at 1, and `base_version`. Reason is required, 10–500 characters. Its outer `verification_source` and `evidence_note` become the reviewed demographic provenance. `patch` permits name, birth_date (including null), sex, identity_status, identity_kind, infant_of_patient_id (including null), phone, email, address, identifiers and related_people. Omitted fields are retained; arrays replace their current set, preserving historical rows. UUID, MRN, facility, audit attribution and merge state cannot be patched.

All corrections follow `pending -> approved|rejected`, with a reviewer different from the proposer. A proposal does not alter patient data. Approval locks the patient and proposal, verifies base version and active canonical state, applies the update, bumps patient version, appends an immutable complete version snapshot and writes minimal audit in the same transaction. Rejected/stale proposals do not silently mutate demographics. Already reviewed proposals cannot be edited. Registration and merge/recovery also append snapshots; runtime has no update/delete permission for snapshots.

Registration idempotency is scoped to facility and hashed key, persisted atomically with patient/MRN/snapshot/audit. Same name or DOB is never treated as idempotency. A frontend should retain one UUID key per draft on network failure and clear it after success or explicit form reset. Replays return the original registration response; use the detail resolver for subsequent changes.

## Domain references and limits

The `mpi/api` boundary exposes minimal `Resolution` and `Resolver`/`ReferenceRecorder` interfaces. Both reference methods require an actual caller-owned GORM transaction. Future clinical writes preserve their original patient UUID, resolve canonical identity and call `RecordReferenceUse` in that same transaction. The reference-use record prevents unsafe recovery after dependent writes; it does not authorize clinical/portal access. Existing encounter references and final clinical documents are not rewritten by merge.

Search/detail/correction/snapshot reads are audited without query values or response bodies; mutation audit is atomic and contains only opaque IDs/action/outcome. Full identity evidence belongs in scoped MPI tables/snapshots. T04 contains no encounter/RME, general clinical relationship resolver, patient portal release or full consent lifecycle. Those later modules must implement their own use-case authorization and consent controls. `related_people` is the T04 evidence foundation for those workflows.

Tests use synthetic data only in explicitly named `_test` PostgreSQL databases. They exercise real identity sessions/CSRF middleware, same-name patients, missing NIK/DOB, infants, facility isolation, active claim uniqueness/history, maker-checker corrections, immutable dates/snapshots, concurrent idempotent registration and exact-candidate priority beyond 500 broad matches. Merge/recovery tests are in `merge_test.go`.
