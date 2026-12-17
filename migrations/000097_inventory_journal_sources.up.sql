-- Inventory uses the existing source -> reviewed journal -> native ledger
-- workflow. Its cost is independent of prices, receivables and cash receipts.
CREATE OR REPLACE FUNCTION finance.coa_matches_dimension(dim text, category text, normal text)
RETURNS boolean LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT CASE
    WHEN dim IN ('patient_ar','payer_ar','cash','bank','inventory') THEN category='asset' AND normal='debit'
    WHEN dim='unbilled_revenue' THEN category='revenue' AND normal='credit'
    WHEN dim IN ('deposit_liability','purchase_clearing') THEN category='liability' AND normal='credit'
    WHEN dim='inventory_opening' THEN category='equity' AND normal='credit'
    WHEN dim IN ('discount','provider_fee','cogs','unit_expense','stock_variance','stock_loss')
      THEN category='expense' AND normal='debit'
    ELSE false
  END
$$;

ALTER TABLE finance.settlement_intents
  DROP CONSTRAINT settlement_intents_kind_check,
  ADD CONSTRAINT settlement_intents_kind_check CHECK(kind IN (
    'cash_receipt','digital_receipt','deposit_receipt','deposit_apply','credit','refund',
    'deposit_refund','package_adjustment','bank_receipt','provider_fee','inventory_cost')),
  DROP CONSTRAINT settlement_source_shape,
  ADD CONSTRAINT settlement_source_shape CHECK (
    total_dr=total_cr AND total_dr>0 AND
    CASE WHEN kind IN ('provider_fee','inventory_cost') THEN
      method='internal' AND party='facility'
      AND patient_id IS NULL AND payment_id IS NULL AND invoice_id IS NULL
      AND cash_mapping_id IS NULL AND ar_mapping_id IS NULL AND deposit_mapping_id IS NULL
      AND verified_provider='' AND provider_event_id='' AND reversal_of_intent_id IS NULL
      AND amount=total_dr AND patient_amount=0 AND payer_amount=0
      AND CASE WHEN kind='provider_fee' THEN
         status IN ('native_pending','voided') AND source_key='bank:provider_fee:'||source_id::text
      ELSE
         status='native_pending' AND source_key='supply:inventory_cost:'||source_id::text
      END
    ELSE
      status='native_pending' AND patient_id IS NOT NULL
      AND cash_mapping_id IS NOT NULL AND ar_mapping_id IS NOT NULL AND deposit_mapping_id IS NOT NULL
      AND patient_amount+payer_amount=amount AND amount=trunc(amount)
      AND patient_amount=trunc(patient_amount) AND payer_amount=trunc(payer_amount)
      AND NOT starts_with(source_key,'bank:provider_fee:')
      AND NOT starts_with(source_key,'supply:inventory_cost:')
    END
  );
CREATE UNIQUE INDEX inventory_cost_per_movement ON finance.settlement_intents(facility_id,source_id)
  WHERE kind='inventory_cost';

-- The regular writer may only supply cash/AR settlement lines. A cost source
-- must be created by the owner trigger on an approved valuation.
DROP TRIGGER settlement_lines_guard ON finance.settlement_intents;
CREATE TRIGGER settlement_lines_guard BEFORE INSERT ON finance.settlement_intents
 FOR EACH ROW WHEN (NEW.kind NOT IN ('provider_fee','inventory_cost')) EXECUTE FUNCTION finance.validate_settlement_lines();
CREATE FUNCTION finance.inventory_cost_writer_guard() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
  IF current_user<>pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid=TG_RELID)) THEN
    RAISE EXCEPTION 'inventory journal source requires approved valuation' USING ERRCODE='23514',CONSTRAINT='inventory_source_requires_approval';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER inventory_cost_writer_guard BEFORE INSERT ON finance.settlement_intents
 FOR EACH ROW WHEN (NEW.kind='inventory_cost') EXECUTE FUNCTION finance.inventory_cost_writer_guard();

CREATE FUNCTION finance.create_inventory_cost() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
  m supply.movements%ROWTYPE;
  inventory_code text;
  offset_code text;
  dim text;
  snapshot jsonb;
  entries jsonb;
BEGIN
  SELECT * INTO STRICT m FROM supply.movements WHERE facility_id=NEW.facility_id AND id=NEW.movement_id;
  dim:=CASE
    WHEN m.kind='opening' THEN 'inventory_opening'
    WHEN m.kind='receipt' THEN 'purchase_clearing'
    WHEN m.kind='destruction' THEN 'stock_loss'
    WHEN m.kind='adjustment' THEN 'stock_variance'
    WHEN m.kind IN ('issue','return') AND m.source_domain='pharmacy.dispensing' THEN 'cogs'
    WHEN m.kind IN ('issue','return') AND m.source_domain='care.consumption' THEN 'unit_expense'
  END;
  IF dim IS NULL OR dim IS DISTINCT FROM NEW.offset_dimension OR m.delta=0 THEN
    RAISE EXCEPTION 'invalid inventory movement for journal source' USING ERRCODE='23514';
  END IF;
  IF m.kind='return' AND NOT EXISTS (
    SELECT 1 FROM finance.inventory_valuations v
     WHERE v.facility_id=NEW.facility_id AND v.movement_id=m.issue_movement_id AND v.status='approved'
       AND v.kind='issue' AND v.batch_id=m.batch_id AND v.offset_dimension=dim
       AND v.offset_account_id=NEW.offset_account_id AND v.inventory_account_id=NEW.inventory_account_id
  ) THEN
    RAISE EXCEPTION 'return must restore the same issue accounts' USING ERRCODE='23514';
  END IF;
  -- The universal validate_settlement_coa trigger rechecks and locks both
  -- account codes and categories. Facility-scoped UUIDs come from the review.
  SELECT a.code,b.code INTO STRICT inventory_code,offset_code
    FROM finance.accounts a JOIN finance.accounts b ON b.facility_id=a.facility_id
   WHERE a.facility_id=NEW.facility_id AND a.id=NEW.inventory_account_id AND b.id=NEW.offset_account_id;
  snapshot:=jsonb_build_object('movement_id',m.id,'movement_kind',m.kind,'source_domain',m.source_domain,
    'issue_movement_id',m.issue_movement_id,'batch_id',m.batch_id,'item_id',m.item_id,'location_id',m.location_id,
    'inventory_account_id',NEW.inventory_account_id,'offset_account_id',NEW.offset_account_id,
    'inventory_account',inventory_code,'offset_account',offset_code,'offset_dimension',dim,
    'delta',m.delta::text,'valuation_version',NEW.version);
  entries:=jsonb_build_array(
    jsonb_build_object('account_code',CASE WHEN m.delta>0 THEN inventory_code ELSE offset_code END,
                       'dimension',CASE WHEN m.delta>0 THEN 'inventory' ELSE dim END,
                       'dr',NEW.amount::numeric(20,4)::text,'cr','0.0000'),
    jsonb_build_object('account_code',CASE WHEN m.delta>0 THEN offset_code ELSE inventory_code END,
                       'dimension',CASE WHEN m.delta>0 THEN dim ELSE 'inventory' END,
                       'dr','0.0000','cr',NEW.amount::numeric(20,4)::text));
  INSERT INTO finance.settlement_intents
    (id,facility_id,source_key,source_id,payload_hash,kind,method,party,amount,patient_amount,payer_amount,
     currency,status,total_dr,total_cr,mapping_snapshot,lines,occurred_at,created_at)
  VALUES (gen_random_uuid(),NEW.facility_id,'supply:inventory_cost:'||m.id::text,m.id,
    encode(sha256(convert_to(jsonb_build_array(NEW.facility_id,snapshot,entries)::text,'UTF8')),'hex'),
    'inventory_cost','internal','facility',NEW.amount,0,0,'IDR','native_pending',
    NEW.amount,NEW.amount,snapshot,entries,m.occurred_at,now());
  RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION finance.create_inventory_cost() FROM PUBLIC,aluraya_runtime;
CREATE TRIGGER create_inventory_cost AFTER UPDATE ON finance.inventory_valuations
  FOR EACH ROW WHEN (NEW.status='approved' AND OLD.status='submitted' AND NEW.amount>0)
  EXECUTE FUNCTION finance.create_inventory_cost();

-- The inventory account is fixed for this batch even after depletion.
-- Keep the original expense account for returns through full valuation of
-- returned quantities. The general COA guard also protects unposted sources.
CREATE INDEX inventory_asset_protection ON finance.inventory_valuations(facility_id,inventory_account_id)
  WHERE status IN ('submitted','approved');
CREATE INDEX inventory_offset_protection ON finance.inventory_valuations(facility_id,offset_account_id)
  WHERE status IN ('submitted','approved');
CREATE FUNCTION finance.guard_inventory_retirement() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM finance.inventory_valuations v
    WHERE v.facility_id=OLD.facility_id AND v.inventory_account_id=OLD.id AND v.status IN ('submitted','approved')
  ) OR EXISTS (
    SELECT 1 FROM finance.inventory_valuations v
    WHERE v.facility_id=OLD.facility_id AND v.offset_account_id=OLD.id AND v.status IN ('submitted','approved')
      AND (v.status='submitted' OR (v.kind='issue' AND -v.delta > (
        SELECT COALESCE(sum(r.delta),0) FROM finance.inventory_valuations r
         WHERE r.facility_id=v.facility_id AND r.issue_movement_id=v.movement_id AND r.kind='return' AND r.status='approved'
      )))
  ) THEN
    RAISE EXCEPTION 'inventory account in use' USING ERRCODE='23514',CONSTRAINT='inventory_account_in_use';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER guard_inventory_retirement BEFORE UPDATE ON finance.accounts
  FOR EACH ROW WHEN (OLD.status='active' AND NEW.status='retired') EXECUTE FUNCTION finance.guard_inventory_retirement();

-- Returns and corrections are separate Supply movements. A standalone
-- ledger reversal would change the balance without a corresponding movement.
CREATE FUNCTION finance.guard_inventory_reversal() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE entry uuid;
BEGIN
  IF TG_TABLE_NAME='reversal_proposals' THEN entry:=NEW.entry_id;
  ELSE entry:=NEW.original_entry_id; END IF;
  IF EXISTS (
    SELECT 1 FROM finance.native_ledger_entries e
    JOIN finance.settlement_intents s ON s.facility_id=e.facility_id AND s.id=e.source_id
     WHERE e.facility_id=NEW.facility_id AND e.id=entry AND e.source_kind='settlement' AND s.kind='inventory_cost'
  ) THEN
    RAISE EXCEPTION 'correct inventory through supply movements' USING ERRCODE='23514',CONSTRAINT='inventory_reversal_blocked';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER guard_inventory_reversal_proposal BEFORE INSERT ON finance.reversal_proposals
 FOR EACH ROW EXECUTE FUNCTION finance.guard_inventory_reversal();
CREATE TRIGGER guard_inventory_reversal BEFORE INSERT ON finance.native_ledger_reversals
 FOR EACH ROW EXECUTE FUNCTION finance.guard_inventory_reversal();
