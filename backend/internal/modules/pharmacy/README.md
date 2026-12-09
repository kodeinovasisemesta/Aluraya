# Pharmacy formulary boundary

This initial module owns the clinical drug formulary. Stock, batches, purchases,
dispensing, medication interaction rules and e-prescribing are later stages.

`New(db).RegisterRoutes(mux, identityAccess)` provides:

- `GET/POST /api/v1/pharmacy/formulary`
- `PATCH /api/v1/pharmacy/formulary/{id}`
- `POST /api/v1/pharmacy/formulary/{id}/{submit|approve|revise}`

Create/full draft patch fields are `code`, `name`, `code_system`, `code_version`,
`dosage_form`, `strength`, `base_unit`, `dispense_unit`, `conversion_factor`,
`effective_from`, optional `effective_to`, optional `mapping` JSON object. Code
is immutable on patch; patch and transitions require the current `version`.

`conversion_factor` is a positive decimal **string** with at most 14 integer and
6 fractional digits, persisted as `numeric(20,6)`. It expresses base units per
dispense unit, for example `"10"` tablets per strip. Strength is source-controlled
text such as `"100 mg"`; this field does not calculate a clinical dose.

Lifecycle, revision retention, separate creator/editor reviewer, Jakarta date
validity, list pagination and transaction/audit behavior match the master coded
catalog contract. States are `draft`, `review`, `active`, `retired`. Revising an
active row creates a new draft; approval retires its predecessor atomically.
Published clinical content cannot be overwritten through runtime SQL or API.

Data must be verified by the hospital's authorized pharmacy owner before a
future prescribing service consumes the active revision. Synthetic development
entries remain drafts and carry a synthetic code system.
