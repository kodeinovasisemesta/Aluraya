# Revenue T05 masters and pricing

This baseline is an engineering policy for review with hospital finance. It does not establish approved hospital tariffs, payer eligibility, BPJS claim rules, GL recognition or ERP delivery. Invoice/payment workflows follow in T11.

All endpoints use `/api/v1/revenue` (`/api/backend/revenue` through Next.js), scoped to the session facility. Initial `revenue.read`, `revenue.write`, `revenue.review`, `revenue.quote`, `revenue.charge.test` and `revenue.charge.reverse` permissions belong to administrators, without financial access inherited by clinician/viewer roles. Origin, session, CSRF, MFA and access audit are enforced by Identity; responses are private/no-store. No master supports deletion.

## Master API

`GET /guarantors|contracts|tariffs|packages` returns `{items,limit,offset}`; bounded `limit` 1–100 (default 50), offset 0–100000, optional `q` name/code. Versioned lists accept `status=draft|submitted|active|retired`. `GET /{resource}/{id}` returns `{item}` for fresh review. POST returns 201 `{item}` and PATCH returns 200 `{item}`. Errors use `{error:{code,message}}`, with 422 invalid input, 409 stale/conflicting data, 403 separate reviewer and 404 object outside the facility.

- Guarantor POST: `{code,name,kind,active?}`; kind `bpjs|insurance|corporate|self_pay`. PATCH: `{version,name?,kind?,active?}`. Code is immutable. Payer master edits bump its version; old quotes retain their captured payer snapshot.
- Contract POST/full draft PATCH: `{version?,code,name,currency:"IDR",guarantor_id,coverage_percent,coverage_cap?,discount_percent,discount_cap?,effective_from,effective_until?}`. Percentages are decimal strings from 0 to 100. Nullable caps are **whole IDR** strings, stored at scale four. Caps apply independently per quote, without a cumulative encounter/annual benefit ledger. Guarantor/code cannot be changed inside a lineage.
- Tariff POST/full draft PATCH: `{version?,code,name,currency:"IDR",service_kind,service_code,service_class_id?,contract_id?,price,effective_from,effective_until?}`. Service kind is `procedure|examination|drug|room|support`; room uses a Master room code, support uses a procedure reference in this baseline. Procedure/examination use Master catalogs, drug uses the Pharmacy formulary. Same-facility service/class references are resolved through injected owner APIs. Code/service kind/code/class/contract are immutable lineage keys.
- Package POST/full draft PATCH: `{version?,code,name,currency:"IDR",price,components:[{service_kind,service_code,quantity,included}],effective_from,effective_until?}`. One to 100 distinct components, at least one included; inclusion is explicitly true/false. Component quantity is positive. Approval freezes the component source IDs/versions. A package quote uses its fixed price, preserving included/excluded quantities and approved source snapshots; changes to source catalogs do not silently change a package.

All amounts/percentages/quantities are JSON **strings**, with at most four fractional digits. Prices are nonnegative, quantity positive. IDR is the only supported currency. Caps require integer IDR (e.g. `"1000"` or `"1000.0000"`); fractional caps, NaN, Infinity, exponent notation and JSON numbers are rejected. PostgreSQL uses finite bounded `numeric(20,4)` and explicit whole-cap constraints.

Versioned models add `id`, `facility_id`, `lineage_id`, `revision`, optimistic `version`, status, creator/editor/submitter/reviewer and timestamps. Content changes only while draft; PATCH must include its current version and all resource input fields. POST `/{contracts|tariffs|packages}/{id}/submit {version}` changes draft to submitted. POST `/approve {version}` requires a reviewer different from creator, last editor and submitter, then activates the version. Approved content is immutable. POST `/revise {version}` on the latest active row creates a draft revision with a new UUID; edit it before submitting.

## Effective dates and cutover

Content dates use `YYYY-MM-DD`; `effective_until` is inclusive. Approval serializes conflicting pricing decisions within the facility, rejecting overlapping competing lineages for the same business key. The tariff key is service kind/code + nullable class + nullable contract; contract key is guarantor/code; package key is code.

A replacement revision must start strictly after its predecessor's start and no earlier than today's Asia/Jakarta day. Approval sets the old version's lifecycle `superseded_from` to the replacement start and retires its status; it does not modify the old price, coverage, components or original dates. Retired versions remain usable for event dates before that **exclusive** cutover. A future replacement is active but cannot price earlier event dates, and the predecessor continues to price until cutover. A version also remains bounded by its original inclusive expiry. Gaps remain unavailable rather than guessing a tariff. Backdated cutover is rejected.

The pricing engine chooses approved active/retired versions eligible at `occurred_at` in the Asia/Jakarta calendar. An explicit tariff revision must match its bound class/contract. Automatic service pricing considers only exact/default contract and exact/default class, preferring contract-specific then class-specific tariffs. Historical charges and quotes never reprice when a new version is approved.

## Quote API and arithmetic

POST `/quotes` accepts `{tariff_id? OR (service_kind,service_code) OR package_id,service_class_id?,contract_id?,guarantor_id?,quantity,occurred_at}`. Selecting a contract determines its guarantor; an explicitly supplied guarantor must agree. Non-self-pay guarantors require a selected valid contract. Package quantities must be whole numbers. Event time is required; this baseline rejects events more than five minutes ahead of server time. Pricing future scheduled services is not a T05 workflow.

The response is 201 `{quote:{id,facility_id,price_snapshot,created_by,created_at,expires_at}}`; GET `/quotes/{id}` reads it, including after expiry. Quotes are immutable and expire for first capture after 15 minutes. Charges persist the entire quote snapshot. Exact capture replay after expiry is governed separately by source idempotency.

Policy `IDR_HALF_UP_4DP_WHOLE_IDR_PER_QUOTE_V1` performs these explicit steps:

1. Unit price × quantity: arbitrary-precision integer product, half-up to four decimals → gross.
2. Gross × discount percentage / 100: half-up to four decimals, capped by the per-quote discount cap and gross → discount.
3. Gross − discount → unrounded net, exactly four decimals.
4. Unrounded net × coverage percentage / 100: half-up to four decimals, capped by whole-IDR coverage cap and unrounded net → unrounded payer share.
5. Unrounded net → final whole-IDR net by half-up. Unrounded payer → whole-IDR payer by half-up, bounded by final net. Patient = final net − final payer, preserving exact conservation.
6. Rounding adjustment = final net − unrounded net. Thus gross − discount + adjustment = net, and patient + payer = net.

Every transport amount has four fractional digits. `price_snapshot` includes `gross_amount`, `discount_amount`, `unrounded_net_amount`, `rounding_adjustment`, `net_amount`, `unrounded_payer_amount`, `patient_amount`, `payer_amount`, currency/scale/policy, selected revision IDs, event time and frozen tariff/contract/payer/package/service/class snapshots. Percent/cap policy is visible in its contract snapshot. Overflow fails; no money passes through binary floats. Pure arithmetic and PostgreSQL Scanner/Valuer tests cover ties, zero/100% discounts, zero caps, maximum numeric values, invalid finite values and split conservation.

## Module boundaries

`revenue/api` defines decimal-string pricing/charge transport contracts. `Price` requires a caller-owned SQL transaction; it never writes Master, Pharmacy, MPI or Finance tables. Root composition injects same-facility owner reference lookups. Future clinical consumers must prove an authorized performed/dispensed/occupied/completed source event and call Revenue inside the same transaction, propagating errors. Order creation and medication administration are not duplicate billing triggers. Package completion creates one fixed-price charge; future fulfillment consumers must suppress separately billing included components using their package-instance context. That clinical fulfillment context is not implemented in T05.

Charge/reversal and Finance pending-intent contracts are implemented in `charge*.go` and the Finance module. MPI snapshots exclude national identifiers/contact/family details. Family links, tariff permission and price previews do not grant clinical access or prove payer eligibility. Native Finance intents are pending evidence, not posted GL or confirmed ERP delivery.
