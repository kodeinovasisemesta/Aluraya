-- Digital attribution is administrative only; no bank settlement or posting.
CREATE FUNCTION finance.bank_receipt_source_valid(fid uuid, sid uuid, account_code text) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS (SELECT 1 FROM finance.settlement_intents si
 JOIN revenue.billing_payments p ON p.id=si.payment_id AND p.facility_id=si.facility_id
 JOIN revenue.billing_receipts r ON r.payment_id=p.id AND r.facility_id=p.facility_id
 WHERE si.id=sid AND si.facility_id=fid AND si.kind IN ('digital_receipt','deposit_receipt') AND si.method='digital' AND si.currency='IDR' AND si.status='native_pending'
 AND si.source_id=si.payment_id AND si.payment_id IS NOT NULL AND (si.mapping_snapshot->'cash'->>'bank_account')=account_code
 AND p.provider ~ '^[a-z][a-z0-9_-]{1,63}$' AND length(p.external_id) BETWEEN 3 AND 200 AND length(p.provider_evidence) BETWEEN 3 AND 500 AND (si.verified_provider='' OR (si.verified_provider=p.provider AND si.provider_event_id<>'')) AND p.method='digital' AND p.status='confirmed' AND p.currency='IDR' AND p.amount=si.amount AND p.party=si.party AND p.confirmed_at=si.occurred_at
 AND r.amount=si.amount AND r.method='digital' AND r.party=si.party
 AND ((si.kind='digital_receipt' AND si.invoice_id IS NOT NULL AND p.kind='invoice' AND p.invoice_id=si.invoice_id)
   OR (si.kind='deposit_receipt' AND si.invoice_id IS NULL AND p.kind='deposit' AND p.invoice_id IS NULL AND p.party='patient'))
 AND EXISTS (SELECT 1 FROM jsonb_array_elements(si.lines) l WHERE l->>'dimension'='bank' AND l->>'account_code'=account_code AND (l->>'dr')::numeric=si.amount AND (l->>'cr')::numeric=0));
$$;
CREATE FUNCTION finance.bank_refund_source_valid(fid uuid, sid uuid, account_code text) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS (SELECT 1 FROM finance.settlement_intents si
 JOIN revenue.billing_refunds rf ON rf.id=si.source_id AND rf.facility_id=si.facility_id
 JOIN revenue.billing_payments p ON p.id=si.payment_id AND p.facility_id=si.facility_id
 WHERE si.id=sid AND si.facility_id=fid AND si.kind IN ('refund','deposit_refund') AND si.method='digital' AND si.currency='IDR' AND si.status='native_pending' AND si.payment_id IS NOT NULL
 AND (si.mapping_snapshot->'cash'->>'bank_account')=account_code
 AND rf.provider ~ '^[a-z][a-z0-9_-]{1,63}$' AND length(rf.external_id) BETWEEN 3 AND 200 AND length(rf.provider_evidence) BETWEEN 3 AND 500 AND (si.verified_provider='' OR (si.verified_provider=rf.provider AND si.provider_event_id<>'')) AND rf.status='confirmed' AND rf.method='digital' AND rf.invoice_id IS NOT DISTINCT FROM si.invoice_id AND rf.payment_id=si.payment_id AND rf.amount=si.amount AND rf.party=si.party AND rf.refunded_at=si.occurred_at
 AND p.status='confirmed' AND p.party=si.party AND p.currency='IDR'
 AND ((si.kind='deposit_refund' AND si.invoice_id IS NULL AND p.kind='deposit' AND p.invoice_id IS NULL AND p.party='patient')
 OR (si.kind='refund' AND si.invoice_id IS NOT NULL AND ((p.kind='invoice' AND p.invoice_id=si.invoice_id) OR
 (p.kind='deposit' AND p.invoice_id IS NULL AND p.party='patient' AND (SELECT COALESCE(sum(a.amount),0) FROM revenue.billing_allocations a WHERE a.facility_id=si.facility_id AND a.payment_id=p.id AND a.invoice_id=si.invoice_id AND a.party=si.party AND a.kind='deposit') >= si.amount))))
 AND EXISTS (SELECT 1 FROM jsonb_array_elements(si.lines) l WHERE l->>'dimension'='bank' AND l->>'account_code'=account_code AND (l->>'cr')::numeric=si.amount AND (l->>'dr')::numeric=0));
$$;
CREATE OR REPLACE FUNCTION finance.guard_cash_bank_receipt_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cb finance.cash_bank_accounts%ROWTYPE; coa finance.accounts%ROWTYPE;
BEGIN
 IF TG_OP='UPDATE' THEN
  IF ROW(NEW.id,NEW.facility_id,NEW.account_id,NEW.settlement_id,NEW.created_by,NEW.created_at,NEW.evidence_ref) IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.account_id,OLD.settlement_id,OLD.created_by,OLD.created_at,OLD.evidence_ref) OR OLD.status<>'active' OR NEW.status<>'cancelled' OR NEW.version<>OLD.version+1 THEN RAISE EXCEPTION 'invalid binding cancellation' USING ERRCODE='23514'; END IF; RETURN NEW;
 END IF;
 IF NEW.status<>'active' OR NEW.version<>1 THEN RAISE EXCEPTION 'invalid binding' USING ERRCODE='23514'; END IF;
 SELECT * INTO cb FROM finance.cash_bank_accounts WHERE id=NEW.account_id AND facility_id=NEW.facility_id FOR SHARE;
 IF NOT FOUND OR cb.status<>'active' OR cb.kind NOT IN ('cash','bank') THEN RAISE EXCEPTION 'active cash account required' USING ERRCODE='23514'; END IF;
 SELECT * INTO coa FROM finance.accounts WHERE id=cb.coa_account_id AND facility_id=NEW.facility_id FOR SHARE;
 IF NOT FOUND OR coa.status<>'active' OR coa.category<>'asset' OR coa.normal_balance<>'debit' THEN RAISE EXCEPTION 'active cash COA required' USING ERRCODE='23514'; END IF;
 IF NOT (CASE cb.kind WHEN 'cash' THEN finance.cash_bank_receipt_source_valid(NEW.facility_id,NEW.settlement_id,coa.code) ELSE finance.bank_receipt_source_valid(NEW.facility_id,NEW.settlement_id,coa.code) END) THEN RAISE EXCEPTION 'cash receipt does not match source' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION finance.guard_cash_bank_refund_binding() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cb finance.cash_bank_accounts%ROWTYPE; coa finance.accounts%ROWTYPE;
BEGIN
 IF TG_OP='UPDATE' THEN
  IF ROW(NEW.id,NEW.facility_id,NEW.account_id,NEW.settlement_id,NEW.created_by,NEW.created_at,NEW.evidence_ref) IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.account_id,OLD.settlement_id,OLD.created_by,OLD.created_at,OLD.evidence_ref) OR OLD.status<>'active' OR NEW.status<>'cancelled' OR NEW.version<>OLD.version+1 THEN RAISE EXCEPTION 'invalid binding cancellation' USING ERRCODE='23514'; END IF; RETURN NEW;
 END IF;
 IF NEW.status<>'active' OR NEW.version<>1 THEN RAISE EXCEPTION 'invalid binding' USING ERRCODE='23514'; END IF;
 SELECT * INTO cb FROM finance.cash_bank_accounts WHERE id=NEW.account_id AND facility_id=NEW.facility_id FOR SHARE;
 IF NOT FOUND OR cb.status<>'active' OR cb.kind NOT IN ('cash','bank') THEN RAISE EXCEPTION 'active cash account required' USING ERRCODE='23514'; END IF;
 SELECT * INTO coa FROM finance.accounts WHERE id=cb.coa_account_id AND facility_id=NEW.facility_id FOR SHARE;
 IF NOT FOUND OR coa.status<>'active' OR coa.category<>'asset' OR coa.normal_balance<>'debit' THEN RAISE EXCEPTION 'active cash COA required' USING ERRCODE='23514'; END IF;
 IF NOT (CASE cb.kind WHEN 'cash' THEN finance.cash_bank_refund_source_valid(NEW.facility_id,NEW.settlement_id,coa.code) ELSE finance.bank_refund_source_valid(NEW.facility_id,NEW.settlement_id,coa.code) END) THEN RAISE EXCEPTION 'cash refund does not match source' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END $$;
GRANT EXECUTE ON FUNCTION finance.bank_receipt_source_valid(uuid,uuid,text), finance.bank_refund_source_valid(uuid,uuid,text) TO aluraya_runtime;
CREATE INDEX finance_settlement_bank_coverage ON finance.settlement_intents
 (facility_id, (mapping_snapshot->'cash'->>'bank_account'), occurred_at DESC, id DESC)
 WHERE method='digital';
