-- Narrow the read-only report to cash-method settlement snapshots in one facility/COA.
CREATE INDEX finance_settlement_cash_coverage ON finance.settlement_intents
 (facility_id, (mapping_snapshot->'cash'->>'cash_account'), occurred_at DESC, id DESC)
 WHERE method='cash';
