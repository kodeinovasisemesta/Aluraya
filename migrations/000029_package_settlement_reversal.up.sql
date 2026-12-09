ALTER TABLE finance.settlement_intents
 ADD COLUMN reversal_of_intent_id uuid REFERENCES finance.settlement_intents(id),
 ADD CONSTRAINT settlement_reversal_kind CHECK(reversal_of_intent_id IS NULL OR kind='package_adjustment');
CREATE UNIQUE INDEX settlement_single_reversal ON finance.settlement_intents(reversal_of_intent_id) WHERE reversal_of_intent_id IS NOT NULL;

CREATE FUNCTION finance.validate_settlement_reversal() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE original finance.settlement_intents%ROWTYPE; reversed_lines jsonb;
BEGIN
 IF NEW.reversal_of_intent_id IS NULL THEN RETURN NEW; END IF;
 SELECT * INTO original FROM finance.settlement_intents WHERE id=NEW.reversal_of_intent_id;
 IF NOT FOUND OR original.reversal_of_intent_id IS NOT NULL OR original.kind<>'package_adjustment'
  OR NEW.facility_id<>original.facility_id OR NEW.patient_id<>original.patient_id
  OR NEW.invoice_id IS DISTINCT FROM original.invoice_id OR NEW.payment_id IS DISTINCT FROM original.payment_id
  OR NEW.method<>original.method OR NEW.party<>original.party
  OR NEW.amount<>-original.amount OR NEW.patient_amount<>-original.patient_amount OR NEW.payer_amount<>-original.payer_amount
  OR NEW.cash_mapping_id<>original.cash_mapping_id OR NEW.ar_mapping_id<>original.ar_mapping_id OR NEW.deposit_mapping_id<>original.deposit_mapping_id
  OR NEW.total_dr<>original.total_cr OR NEW.total_cr<>original.total_dr
  OR (NEW.mapping_snapshot-ARRAY['reversal_of_intent_id','reversal_of_source_id']) IS DISTINCT FROM original.mapping_snapshot
  OR NEW.mapping_snapshot->>'reversal_of_intent_id' IS DISTINCT FROM original.id::text
  OR NEW.mapping_snapshot->>'reversal_of_source_id' IS DISTINCT FROM original.source_id::text
 THEN RAISE EXCEPTION 'package reversal must preserve and negate original settlement' USING ERRCODE='23514'; END IF;
 SELECT jsonb_agg(value || jsonb_build_object('dr',value->>'cr','cr',value->>'dr') ORDER BY ord)
 INTO reversed_lines FROM jsonb_array_elements(original.lines) WITH ORDINALITY AS l(value,ord);
 IF NEW.lines IS DISTINCT FROM reversed_lines THEN RAISE EXCEPTION 'package reversal must swap exact original DR/CR' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END;$$;
CREATE TRIGGER settlement_reversal_guard BEFORE INSERT ON finance.settlement_intents FOR EACH ROW EXECUTE FUNCTION finance.validate_settlement_reversal();
GRANT EXECUTE ON FUNCTION finance.validate_settlement_reversal() TO aluraya_runtime;
