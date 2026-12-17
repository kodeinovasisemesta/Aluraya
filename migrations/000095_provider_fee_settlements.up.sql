-- Extend the source dimension policy, keeping existing mappings unchanged.
CREATE OR REPLACE FUNCTION finance.coa_matches_dimension(dim text, category text, normal text)
RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT CASE
    WHEN dim IN ('patient_ar','payer_ar','cash','bank') THEN category='asset' AND normal='debit'
    WHEN dim='unbilled_revenue' THEN category='revenue' AND normal='credit'
    WHEN dim='deposit_liability' THEN category='liability' AND normal='credit'
    WHEN dim IN ('discount','provider_fee') THEN category='expense' AND normal='debit'
    ELSE false
  END
$$;

-- Retain the original retirement guards, excluding voided fees from the
-- pending-source check. Posted sources still use ledger evidence.
CREATE OR REPLACE FUNCTION finance.guard_coa_retirement() RETURNS trigger LANGUAGE plpgsql AS $$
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
  -- A native_pending source can already be posted. Determine whether it still
  -- needs posting from the ledger receipt, and ignore zero-value allocations.
  IF EXISTS (
    SELECT 1 FROM (
      SELECT 'intent' AS kind,id,lines FROM finance.posting_intents WHERE facility_id=OLD.facility_id
      UNION ALL
      SELECT 'settlement',id,lines FROM finance.settlement_intents WHERE facility_id=OLD.facility_id AND status='native_pending'
    ) src
    WHERE NOT EXISTS (SELECT 1 FROM finance.native_ledger_entries e WHERE e.facility_id=OLD.facility_id AND e.source_kind=src.kind AND e.source_id=src.id)
      AND EXISTS (SELECT 1 FROM jsonb_array_elements(src.lines) l WHERE lower(l->>'account_code')=lower(OLD.code)
                  AND ((l->>'dr')::numeric>0 OR (l->>'cr')::numeric>0))
  ) THEN
    RAISE EXCEPTION 'unposted source references account' USING ERRCODE='23514', CONSTRAINT='finance_coa_unposted_reference';
  END IF;
  RETURN NEW;
END $$;

-- A bank fee belongs to a reviewed receipt group, never to a patient.
-- Retain all mandatory mappings and whole-rupiah checks on billing sources.
ALTER TABLE finance.settlement_intents
  DROP CONSTRAINT settlement_intents_kind_check,
  ADD CONSTRAINT settlement_intents_kind_check CHECK(kind IN (
    'cash_receipt','digital_receipt','deposit_receipt','deposit_apply','credit','refund',
    'deposit_refund','package_adjustment','bank_receipt','provider_fee')),
  ALTER COLUMN patient_id DROP NOT NULL,
  ALTER COLUMN cash_mapping_id DROP NOT NULL,
  ALTER COLUMN ar_mapping_id DROP NOT NULL,
  ALTER COLUMN deposit_mapping_id DROP NOT NULL,
  DROP CONSTRAINT settlement_intents_status_check,
  DROP CONSTRAINT settlement_intents_check1,
  ADD CONSTRAINT settlement_source_shape CHECK (
    total_dr=total_cr AND total_dr>0 AND
    CASE WHEN kind='provider_fee' THEN
      status IN ('native_pending','voided') AND method='internal' AND party='facility'
      AND patient_id IS NULL AND payment_id IS NULL AND invoice_id IS NULL
      AND cash_mapping_id IS NULL AND ar_mapping_id IS NULL AND deposit_mapping_id IS NULL
      AND verified_provider='' AND provider_event_id='' AND reversal_of_intent_id IS NULL
      AND amount=total_dr AND patient_amount=0 AND payer_amount=0
      AND source_key='bank:provider_fee:'||source_id::text
    ELSE
      status='native_pending' AND patient_id IS NOT NULL
      AND cash_mapping_id IS NOT NULL AND ar_mapping_id IS NOT NULL AND deposit_mapping_id IS NOT NULL
      AND patient_amount+payer_amount=amount AND amount=trunc(amount)
      AND patient_amount=trunc(patient_amount) AND payer_amount=trunc(payer_amount)
      AND NOT starts_with(source_key,'bank:provider_fee:')
    END
  );
CREATE UNIQUE INDEX provider_fee_per_group ON finance.settlement_intents(facility_id,source_id)
 WHERE kind='provider_fee';

-- The runtime still inserts ordinary settlements, but may not construct fees.
-- Only the owner trigger builds fee lines and snapshots from locked records.
CREATE FUNCTION finance.provider_fee_writer_guard() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
  IF current_user<>pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid=TG_RELID))
     OR NEW.status<>'native_pending' THEN
    RAISE EXCEPTION 'provider fees originate in approved bank groups' USING ERRCODE='23514';
  END IF;
  RETURN NEW;
END $$;
DROP TRIGGER settlement_lines_guard ON finance.settlement_intents;
CREATE TRIGGER settlement_lines_guard BEFORE INSERT ON finance.settlement_intents
 FOR EACH ROW WHEN (NEW.kind<>'provider_fee') EXECUTE FUNCTION finance.validate_settlement_lines();
CREATE TRIGGER provider_fee_writer_guard BEFORE INSERT ON finance.settlement_intents
 FOR EACH ROW WHEN (NEW.kind='provider_fee') EXECUTE FUNCTION finance.provider_fee_writer_guard();

CREATE FUNCTION finance.create_provider_fee(gid uuid) RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE
  g finance.bank_statement_groups%ROWTYPE;
  bank finance.accounts%ROWTYPE;
  snapshot jsonb;
  entries jsonb;
BEGIN
  SELECT * INTO STRICT g FROM finance.bank_statement_groups WHERE id=gid FOR UPDATE;
  IF g.status<>'approved' OR g.binding_kind<>'receipt' OR g.fee_amount<=0
     OR finance.bank_statement_group_valid(g.id) IS NOT TRUE THEN
    RAISE EXCEPTION 'invalid provider fee group' USING ERRCODE='23514';
  END IF;
  SELECT a.* INTO STRICT bank FROM finance.cash_bank_accounts b
    JOIN finance.accounts a ON (a.facility_id,a.id)=(b.facility_id,b.coa_account_id)
    WHERE b.facility_id=g.facility_id AND b.id=g.account_id AND b.kind='bank' AND b.status='active'
    FOR SHARE OF b,a;
  snapshot:=jsonb_build_object('group_id',g.id,'group_version',g.version,'statement_id',g.statement_id,
    'account_id',g.account_id,'bank_coa_id',bank.id,'bank_account',bank.code,
    'fee_account_id',g.fee_account_id,'fee_account_code',g.fee_account_code,'fee_evidence_ref',g.fee_evidence_ref);
  entries:=jsonb_build_array(
    jsonb_build_object('account_code',g.fee_account_code,'dimension','provider_fee','dr',g.fee_amount::text,'cr','0.0000'),
    jsonb_build_object('account_code',bank.code,'dimension','bank','dr','0.0000','cr',g.fee_amount::text));
  INSERT INTO finance.settlement_intents
    (id,facility_id,source_key,source_id,payload_hash,kind,method,party,amount,patient_amount,payer_amount,
     currency,status,total_dr,total_cr,mapping_snapshot,lines,occurred_at,created_at)
  VALUES (gen_random_uuid(),g.facility_id,'bank:provider_fee:'||g.id::text,g.id,
    encode(sha256(convert_to(jsonb_build_array(g.facility_id,snapshot,entries)::text,'UTF8')),'hex'),
    'provider_fee','internal','facility',g.fee_amount,0,0,'IDR','native_pending',
    g.fee_amount,g.fee_amount,snapshot,entries,g.reviewed_at,now())
  ON CONFLICT (facility_id,source_id) WHERE kind='provider_fee' DO NOTHING;
END $$;
REVOKE ALL ON FUNCTION finance.create_provider_fee(uuid) FROM PUBLIC,aluraya_runtime;

CREATE FUNCTION finance.sync_provider_fee() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE fee_id uuid;
BEGIN
  IF current_setting('transaction_isolation')<>'read committed' THEN
    RAISE EXCEPTION 'fee group requires a fresh snapshot' USING ERRCODE='23514';
  END IF;
  IF NEW.status='approved' THEN
    PERFORM finance.create_provider_fee(NEW.id);
    RETURN NULL;
  END IF;
  SELECT id INTO fee_id FROM finance.settlement_intents
    WHERE facility_id=NEW.facility_id AND kind='provider_fee' AND source_id=NEW.id;
  IF NOT FOUND THEN RETURN NULL; END IF; -- historical invalid group
  IF EXISTS (
    SELECT 1 FROM finance.journals j
    LEFT JOIN finance.native_ledger_entries e ON e.facility_id=j.facility_id AND e.journal_id=j.id
    LEFT JOIN finance.native_ledger_reversals r ON r.facility_id=e.facility_id AND r.original_entry_id=e.id
    WHERE j.facility_id=NEW.facility_id AND j.source_kind='settlement' AND j.source_id=fee_id
      AND j.status NOT IN ('cancelled','withdrawn') AND r.id IS NULL
  ) THEN
    RAISE EXCEPTION 'cancel, withdraw or reverse the fee journal before voiding its group'
      USING ERRCODE='23514', CONSTRAINT='provider_fee_live_journal';
  END IF;
  -- Preserve immutable posted evidence including its reversal. Remove only
  -- unbooked fees from the pending queue and release their COA retirement lock.
  UPDATE finance.settlement_intents SET status='voided' WHERE id=fee_id
    AND NOT EXISTS (SELECT 1 FROM finance.native_ledger_entries
      WHERE facility_id=NEW.facility_id AND source_kind='settlement' AND source_id=fee_id);
  RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION finance.sync_provider_fee() FROM PUBLIC,aluraya_runtime;
CREATE TRIGGER sync_provider_fee AFTER UPDATE ON finance.bank_statement_groups
  FOR EACH ROW WHEN (NEW.fee_amount>0 AND OLD.status<>NEW.status AND NEW.status IN ('approved','voided'))
  EXECUTE FUNCTION finance.sync_provider_fee();

-- Serialize creation/review/posting with a concurrent void. Withdrawal and
-- cancellation remain possible if a member becomes invalid after approval.
CREATE FUNCTION finance.guard_provider_fee_booking() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE gid uuid;
BEGIN
  SELECT source_id INTO gid FROM finance.settlement_intents
    WHERE facility_id=NEW.facility_id AND id=NEW.source_id AND kind='provider_fee';
  IF NOT FOUND THEN RETURN NEW; END IF;
  PERFORM 1 FROM finance.bank_statement_groups
    WHERE facility_id=NEW.facility_id AND id=gid AND status='approved' FOR SHARE;
  IF NOT FOUND OR finance.bank_statement_group_valid(gid) IS NOT TRUE THEN
    RAISE EXCEPTION 'fee requires an approved, valid bank group' USING ERRCODE='23514';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER provider_fee_journal_guard BEFORE INSERT OR UPDATE ON finance.journals
  FOR EACH ROW WHEN (NEW.source_kind='settlement' AND NEW.status IN ('draft','submitted','approved'))
  EXECUTE FUNCTION finance.guard_provider_fee_booking();
CREATE TRIGGER provider_fee_ledger_guard BEFORE INSERT ON finance.native_ledger_entries
  FOR EACH ROW WHEN (NEW.source_kind='settlement') EXECUTE FUNCTION finance.guard_provider_fee_booking();

-- Reconstruct only still valid approved fees. No automatic journal or posting.
SELECT finance.create_provider_fee(id) FROM finance.bank_statement_groups
 WHERE status='approved' AND fee_amount>0 AND finance.bank_statement_group_valid(id);
