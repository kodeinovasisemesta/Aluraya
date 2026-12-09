-- Period-scoped movement reporting. No data, posting, or configuration seed.
CREATE INDEX native_ledger_entries_period_movement ON finance.native_ledger_entries (facility_id, period_id, accounting_date, id);
CREATE INDEX native_ledger_reversals_period_movement ON finance.native_ledger_reversals (facility_id, period_id, accounting_date, id);
