# Master boundary

`New(db).RegisterRoutes(mux, identityAccess)` exposes facility-scoped organization
and coded catalogs. Other modules consume only `master/api.Resolver`; the supplied
transaction keeps a validated unit/procedure locked for sharing until commit.
Reference validation never grants clinical privilege.

## Organization

`GET/POST /api/v1/master/organization/{kind}` and
`PATCH /api/v1/master/organization/{kind}/{id}` support these URL kinds:

| URL kind | Required parent |
| --- | --- |
| facilities | None; ID is the authenticated facility ID |
| units | Active facility |
| rooms | Active unit |
| beds | Active room |
| warehouses | Active facility or unit |
| service-classes | Active facility |

Create fields: `code`, `name`, `parent_id` where required, optional `attributes`
JSON object. Optional `id` is accepted only for the authenticated facility, or
for adopting the authenticated account's unit ID when creating its initial unit.
Additional units receive generated IDs. Existing nodes are never overwritten.

Patch fields: `version`, optional `name`, `active`, `attributes`. Code, parent,
facility and ID cannot be reassigned. Disabling a node with active children is a
conflict; disable children first. Reactivation checks the current parent.

## Coded catalogs

`GET/POST /api/v1/master/catalogs`, `PATCH /api/v1/master/catalogs/{id}` and
`POST /api/v1/master/catalogs/{id}/{submit|approve|revise}`.

Create/full draft patch fields: `kind` (`diagnosis`, `procedure`, `examination`,
`unit`), `code`, `name`, `code_system`, `code_version`, `effective_from`, optional
`effective_to`, optional `mapping` JSON object. Patch also requires `version`;
code/kind remain unchanged. Transition payload is `{ "version": 1 }`.

The lifecycle is `draft → review → active → retired`. Approver differs from both
creator and last editor. Approval requires a currently effective inclusive date
range in Asia/Jakarta; future/expired entries return 422. Code system/version and
external mappings are supplied by the verified source owner; no licensed clinical
terminology is bundled.

`revise` applies to the current active row only and creates a new draft ID with
the same `lineage_id` and incremented `revision`. The prior row stays active until
the replacement is approved, then becomes retired. Submitted content and stable
revision identity are protected by PostgreSQL triggers. Downstream clinical
transactions must retain the selected revision ID and their required snapshot.

## Shared HTTP behavior

List queries accept optional `q` (name/code), `limit` (1–100, default 50), `offset`
(0–100000), plus optional catalog `kind`. Empty `q` is valid. Responses are
`{items: [], limit, offset}` or `{item: {...}}`; dates use `YYYY-MM-DD`.
Optimistic/lifecycle/duplicate conflicts return 409, invalid input/reference 422,
self review 403, and inaccessible IDs 404. Mutations and their minimal audit
events commit atomically. Runtime has no delete/truncate or schema DDL grant.
