-- Preserve prior mappings and financial evidence. Validate new activations under
-- the same account locks as cash/bank activation and journal preparation.
CREATE FUNCTION finance.coa_matches_dimension(dim text, category text, normal text)
RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT CASE
    WHEN dim IN ('patient_ar','payer_ar','cash','bank') THEN category='asset' AND normal='debit'
    WHEN dim='unbilled_revenue' THEN category='revenue' AND normal='credit'
    WHEN dim='deposit_liability' THEN category='liability' AND normal='credit'
    WHEN dim='discount' THEN category='expense' AND normal='debit'
    ELSE false
  END
$$;
GRANT EXECUTE ON FUNCTION finance.coa_matches_dimension(text,text,text) TO aluraya_runtime;

CREATE FUNCTION finance.check_mapping_coa() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  codes text[];
  dimensions text[];
  other_codes text[];
  a finance.accounts%ROWTYPE;
  idx integer;
  matched integer := 0;
BEGIN
  IF current_setting('transaction_isolation') <> 'read committed' THEN
    RAISE EXCEPTION 'mapping approval requires a fresh snapshot' USING ERRCODE='23514';
  END IF;
  -- Serialize both directions, including when the opposite mapping does not exist yet.
  PERFORM pg_advisory_xact_lock(hashtextextended('finance-mapping:' || NEW.facility_id::text, 0));
  IF TG_TABLE_NAME='mappings' THEN
    codes := ARRAY[NEW.patient_ar_account, NEW.payer_ar_account, NEW.unbilled_revenue_account];
    dimensions := ARRAY['patient_ar','payer_ar','unbilled_revenue'];
    SELECT ARRAY[lower(cash_account), lower(bank_account), lower(deposit_liability_account), lower(discount_account)]
      INTO other_codes FROM finance.cash_mappings WHERE facility_id=NEW.facility_id AND status='active';
  ELSE
    codes := ARRAY[NEW.cash_account, NEW.bank_account, NEW.deposit_liability_account, NEW.discount_account];
    dimensions := ARRAY['cash','bank','deposit_liability','discount'];
    SELECT ARRAY[lower(patient_ar_account), lower(payer_ar_account), lower(unbilled_revenue_account)]
      INTO other_codes FROM finance.mappings WHERE facility_id=NEW.facility_id AND status='active';
    IF NOT FOUND THEN
      RAISE EXCEPTION 'active AR mapping required' USING ERRCODE='23514';
    END IF;
  END IF;

  -- Each code must resolve once, including its spelling. Cash/bank links
  -- compare the frozen account code with the COA exactly.
  FOR a IN SELECT * FROM finance.accounts
    WHERE facility_id=NEW.facility_id AND lower(code) IN (SELECT lower(c) FROM unnest(codes) c)
    ORDER BY lower(code), id FOR SHARE
  LOOP
    idx := array_position(codes, a.code);
    IF idx IS NULL OR a.status <> 'active' OR finance.coa_matches_dimension(dimensions[idx],a.category,a.normal_balance) IS NOT TRUE THEN
      RAISE EXCEPTION 'invalid account for mapping' USING ERRCODE='23514', CONSTRAINT='finance_mapping_coa';
    END IF;
    IF lower(a.code)=ANY(other_codes) THEN
      RAISE EXCEPTION 'overlapping account mappings' USING ERRCODE='23514', CONSTRAINT='finance_mapping_overlap';
    END IF;
    matched := matched+1;
  END LOOP;
  IF matched <> cardinality(codes) THEN
    RAISE EXCEPTION 'missing or duplicate mapping account' USING ERRCODE='23514', CONSTRAINT='finance_mapping_coa';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER mapping_coa_before_activation BEFORE INSERT OR UPDATE ON finance.mappings
  FOR EACH ROW WHEN (NEW.status='active') EXECUTE FUNCTION finance.check_mapping_coa();
CREATE TRIGGER cash_mapping_coa_before_activation BEFORE INSERT OR UPDATE ON finance.cash_mappings
  FOR EACH ROW WHEN (NEW.status='active') EXECUTE FUNCTION finance.check_mapping_coa();

-- A reviewer may return an unapproved mapping for correction. Content remains
-- immutable on return and may only be edited by a subsequent draft update.
CREATE OR REPLACE FUNCTION finance.protect_cash_mapping() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF ROW(NEW.id,NEW.facility_id,NEW.lineage_id,NEW.code,NEW.revision,NEW.created_by,NEW.created_at)
     IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.lineage_id,OLD.code,OLD.revision,OLD.created_by,OLD.created_at)
     OR NEW.version<>OLD.version+1 THEN
    RAISE EXCEPTION 'cash mapping identity/version immutable' USING ERRCODE='23514';
  END IF;
  IF OLD.status<>'draft' AND (to_jsonb(NEW)-ARRAY['status','version','submitted_by','reviewed_by','reviewed_at','updated_at'])
     IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['status','version','submitted_by','reviewed_by','reviewed_at','updated_at']) THEN
    RAISE EXCEPTION 'cash mapping content immutable' USING ERRCODE='23514';
  END IF;
  IF NOT ((OLD.status='draft' AND NEW.status IN ('draft','submitted'))
       OR (OLD.status='submitted' AND NEW.status='draft' AND NEW.submitted_by IS NULL AND NEW.reviewed_by IS NULL AND NEW.reviewed_at IS NULL)
       OR (OLD.status='submitted' AND NEW.status='active' AND NEW.submitted_by IS NOT DISTINCT FROM OLD.submitted_by)
       OR (OLD.status='active' AND NEW.status='retired' AND ROW(NEW.submitted_by,NEW.reviewed_by,NEW.reviewed_at)
           IS NOT DISTINCT FROM ROW(OLD.submitted_by,OLD.reviewed_by,OLD.reviewed_at))) THEN
    RAISE EXCEPTION 'cash mapping lifecycle invalid' USING ERRCODE='23514';
  END IF;
  RETURN NEW;
END $$;

CREATE INDEX coa_historic_charge ON finance.posting_intents(facility_id,mapping_id)
  WHERE source_type='charge';
CREATE INDEX coa_deposit_movements ON finance.settlement_intents(facility_id,deposit_mapping_id,payment_id)
  WHERE kind IN ('deposit_receipt','deposit_apply','deposit_refund');

-- Approval and source creation acquire SHARE locks. Retirement obtains the
-- conflicting account row lock before rechecking committed dependencies.
CREATE FUNCTION finance.guard_coa_retirement() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF current_setting('transaction_isolation') <> 'read committed' THEN
    RAISE EXCEPTION 'COA retirement requires a fresh snapshot' USING ERRCODE='23514';
  END IF;
  IF EXISTS (SELECT 1 FROM finance.mappings WHERE facility_id=OLD.facility_id AND status='active'
             AND lower(OLD.code) IN (lower(patient_ar_account),lower(payer_ar_account),lower(unbilled_revenue_account)))
    OR EXISTS (SELECT 1 FROM finance.cash_mappings WHERE facility_id=OLD.facility_id AND status='active'
             AND lower(OLD.code) IN (lower(cash_account),lower(bank_account),lower(deposit_liability_account),lower(discount_account)))
    OR EXISTS (SELECT 1 FROM finance.cash_bank_accounts WHERE facility_id=OLD.facility_id AND status='active' AND coa_account_id=OLD.id)
  THEN
    RAISE EXCEPTION 'account in active use' USING ERRCODE='23514', CONSTRAINT='finance_coa_active_reference';
  END IF;
  -- Posting a charge does not discharge an invoice. There is no terminal
  -- invoice close that rules out a future credit/refund. Keep the original
  -- receivable codes for unreversed allocations, even if already posted.
  IF EXISTS (
    SELECT 1 FROM finance.mappings m
    JOIN finance.posting_intents p ON (p.facility_id,p.mapping_id)=(m.facility_id,m.id)
    WHERE m.facility_id=OLD.facility_id AND p.source_type='charge'
      AND ((p.patient_amount>0 AND lower(m.patient_ar_account)=lower(OLD.code))
        OR (p.payer_amount>0 AND lower(m.payer_ar_account)=lower(OLD.code)))
      AND NOT EXISTS (SELECT 1 FROM finance.posting_intents r
                      WHERE r.facility_id=p.facility_id AND r.reversal_of_intent_id=p.id)
  ) OR EXISTS (
    -- A package can transfer the receivable to the other party.
    SELECT 1 FROM finance.settlement_intents p
    WHERE p.facility_id=OLD.facility_id AND p.kind='package_adjustment' AND p.reversal_of_intent_id IS NULL
      AND EXISTS (SELECT 1 FROM jsonb_array_elements(p.lines) l WHERE lower(l->>'account_code')=lower(OLD.code))
      AND NOT EXISTS (SELECT 1 FROM finance.settlement_intents r
                      WHERE r.facility_id=p.facility_id AND r.reversal_of_intent_id=p.id)
  ) THEN
    RAISE EXCEPTION 'unreversed historical allocation' USING ERRCODE='23514', CONSTRAINT='finance_coa_historical_ar';
  END IF;
  -- Match by original payment as well as mapping. Only a successful
  -- application or direct refund consumes deposit liability. A refund on an
  -- invoice paid by deposit never reopens the original deposit.
  IF EXISTS (
    SELECT 1 FROM finance.cash_mappings m
    JOIN finance.settlement_intents s ON (s.facility_id,s.deposit_mapping_id)=(m.facility_id,m.id)
    WHERE m.facility_id=OLD.facility_id AND lower(m.deposit_liability_account)=lower(OLD.code)
      AND s.kind IN ('deposit_receipt','deposit_apply','deposit_refund')
    GROUP BY s.deposit_mapping_id,s.payment_id
    HAVING SUM(CASE WHEN s.kind='deposit_receipt' THEN s.amount ELSE -s.amount END)<>0
  ) THEN
    RAISE EXCEPTION 'open historical deposit' USING ERRCODE='23514', CONSTRAINT='finance_coa_historical_deposit';
  END IF;
  -- native_pending is an immutable source state. Determine whether it still
  -- needs posting from the ledger receipt, and ignore zero-value allocations.
  IF EXISTS (
    SELECT 1 FROM (
      SELECT 'intent' AS kind,id,lines FROM finance.posting_intents WHERE facility_id=OLD.facility_id
      UNION ALL
      SELECT 'settlement',id,lines FROM finance.settlement_intents WHERE facility_id=OLD.facility_id
    ) src
    WHERE NOT EXISTS (SELECT 1 FROM finance.native_ledger_entries e WHERE e.facility_id=OLD.facility_id AND e.source_kind=src.kind AND e.source_id=src.id)
      AND EXISTS (SELECT 1 FROM jsonb_array_elements(src.lines) l WHERE lower(l->>'account_code')=lower(OLD.code)
                  AND ((l->>'dr')::numeric>0 OR (l->>'cr')::numeric>0))
  ) THEN
    RAISE EXCEPTION 'unposted source references account' USING ERRCODE='23514', CONSTRAINT='finance_coa_unposted_reference';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER guard_coa_retirement BEFORE UPDATE ON finance.accounts
  FOR EACH ROW WHEN (OLD.status='active' AND NEW.status='retired') EXECUTE FUNCTION finance.guard_coa_retirement();

-- An old invoice or a deposit may still use an earlier mapping. Never rewrite
-- its snapshot or silently move a new settlement to a different account.
CREATE FUNCTION finance.lock_intent_coa() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  row_data record;
  matched integer := 0;
  required integer;
BEGIN
  -- Resolve every nonzero line, not just accounts which happen to exist.
  -- The same guard applies to legacy sources when they reach the ledger.
  SELECT count(*) INTO required FROM jsonb_array_elements(NEW.lines) l
    WHERE (l->>'dr')::numeric>0 OR (l->>'cr')::numeric>0;
  FOR row_data IN
    SELECT a.status,a.category,a.normal_balance,l->>'dimension' AS dim
    FROM finance.accounts a JOIN jsonb_array_elements(NEW.lines) l ON lower(a.code)=lower(l->>'account_code')
    WHERE a.facility_id=NEW.facility_id AND ((l->>'dr')::numeric>0 OR (l->>'cr')::numeric>0)
    ORDER BY lower(a.code),a.id FOR SHARE OF a
  LOOP
    IF row_data.status<>'active' OR finance.coa_matches_dimension(row_data.dim,row_data.category,row_data.normal_balance) IS NOT TRUE THEN
      RAISE EXCEPTION 'incompatible or inactive source account' USING ERRCODE='23514', CONSTRAINT='finance_mapping_coa';
    END IF;
    matched:=matched+1;
  END LOOP;
  IF matched<>required THEN
    RAISE EXCEPTION 'missing source account' USING ERRCODE='23514', CONSTRAINT='finance_mapping_coa';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER validate_posting_coa BEFORE INSERT ON finance.posting_intents FOR EACH ROW EXECUTE FUNCTION finance.lock_intent_coa();
CREATE TRIGGER validate_settlement_coa BEFORE INSERT ON finance.settlement_intents FOR EACH ROW EXECUTE FUNCTION finance.lock_intent_coa();
CREATE TRIGGER validate_ledger_coa BEFORE INSERT ON finance.native_ledger_entries FOR EACH ROW EXECUTE FUNCTION finance.lock_intent_coa();
CREATE TRIGGER validate_new_journal_coa BEFORE INSERT ON finance.journals
  FOR EACH ROW EXECUTE FUNCTION finance.lock_intent_coa();
CREATE TRIGGER validate_review_journal_coa BEFORE UPDATE ON finance.journals
  FOR EACH ROW WHEN (NEW.status='submitted' OR (OLD.status='submitted' AND NEW.status='approved'))
  EXECUTE FUNCTION finance.lock_intent_coa();
