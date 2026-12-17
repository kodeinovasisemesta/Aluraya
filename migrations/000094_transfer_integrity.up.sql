-- Require a current MFA session, including for direct runtime writes.
CREATE FUNCTION finance.authorize_transfer(f uuid,actor uuid,perm text) RETURNS void LANGUAGE plpgsql
 SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 PERFORM 1 FROM iam.users u JOIN iam.roles r ON r.code=u.role JOIN iam.sessions s ON s.user_id=u.id
  WHERE u.facility_id=f AND u.id=actor AND u.active AND u.mfa_secret<>'' AND r.active
    AND perm IN ('finance.write','finance.review')
    AND ((r.system AND (r.code='admin' OR (perm='finance.write' AND r.code='finance_maker')
          OR (perm='finance.review' AND r.code='finance_reviewer')))
         OR (NOT r.system AND r.permissions @> jsonb_build_array('finance.read',perm)))
    AND (u.permissions IS NULL OR u.permissions @> jsonb_build_array('finance.read',perm))
    AND s.token_hash=current_setting('aluraya.session_hash',true) AND s.mfa_authenticated AND s.expires_at>clock_timestamp()
    FOR SHARE OF u,r,s;
 IF NOT FOUND THEN RAISE EXCEPTION 'verified finance session required' USING ERRCODE='42501'; END IF;
END $$;
REVOKE ALL ON FUNCTION finance.authorize_transfer FROM PUBLIC;
GRANT EXECUTE ON FUNCTION finance.authorize_transfer TO aluraya_runtime;
CREATE FUNCTION finance.authorize_transfer_write() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN PERFORM finance.authorize_transfer(NEW.facility_id,NEW.created_by,'finance.write');
 ELSE PERFORM finance.authorize_transfer(NEW.facility_id,NEW.reviewed_by,'finance.review'); END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER authorize_transfer_write BEFORE INSERT OR UPDATE ON finance.payer_remittances
 FOR EACH ROW EXECUTE FUNCTION finance.authorize_transfer_write();

-- Check the frozen evidence, never the currently active cash mapping.
CREATE FUNCTION finance.bank_transfer_source_valid(f uuid,sid uuid,bank_code text)
RETURNS boolean LANGUAGE sql STABLE STRICT AS $$
 SELECT EXISTS (
  SELECT 1 FROM finance.settlement_intents s
  JOIN revenue.billing_payments p ON p.id=s.payment_id AND p.facility_id=s.facility_id
  JOIN finance.payer_remittances t ON t.id=p.bank_transfer_id AND t.facility_id=p.facility_id
  JOIN revenue.billing_invoices i ON i.id=p.invoice_id AND i.facility_id=p.facility_id
  JOIN revenue.billing_receipts r ON r.payment_id=p.id AND r.facility_id=p.facility_id
  JOIN revenue.billing_allocations a ON a.payment_id=p.id AND a.facility_id=p.facility_id AND a.kind='payment'
  WHERE s.facility_id=f AND s.id=sid AND s.kind='bank_receipt' AND s.source_key='billing:bank_receipt:'||p.id::text
    AND s.cash_mapping_id=t.cash_mapping_id AND s.mapping_snapshot->'cash'->>'bank_account'=bank_code
    AND t.status='confirmed' AND p.method='bank_transfer' AND p.status='confirmed' AND p.created_by=t.reviewed_by
    AND p.received_at=t.received_at AND s.occurred_at=t.received_at AND p.amount=s.amount
    AND p.invoice_id=s.invoice_id AND p.original_patient_id=s.patient_id AND i.original_patient_id=s.patient_id
    AND r.amount=p.amount AND a.amount=p.amount AND a.invoice_id=p.invoice_id
    AND t.items @> jsonb_build_array(jsonb_build_object('invoice_number',i.number,'amount',p.amount::text))
    AND jsonb_array_length(s.lines)=2 AND s.total_dr=s.amount
    AND EXISTS (SELECT 1 FROM jsonb_array_elements(s.lines) l WHERE l->>'dimension'='bank' AND (l->>'dr')::numeric=s.amount)
    AND EXISTS (SELECT 1 FROM jsonb_array_elements(s.lines) l WHERE l->>'dimension'='payer_ar' AND (l->>'cr')::numeric=s.amount)
 )
$$;
GRANT EXECUTE ON FUNCTION finance.bank_transfer_source_valid(uuid,uuid,text) TO aluraya_runtime;

-- The billing service inserts a payment, records its source, confirms it,
-- then issues the receipt and allocation. Validate the complete result at commit.
CREATE FUNCTION finance.check_transfer_completion() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE f uuid:=NEW.facility_id; transfer uuid; payment uuid; bank_code text; expected int; actual int;
BEGIN
 IF TG_TABLE_NAME='payer_remittances' THEN
   transfer:=NEW.id;
 ELSIF TG_TABLE_NAME='billing_payments' THEN
   transfer:=NEW.bank_transfer_id;
   payment:=NEW.id;
 ELSE
   payment:=NEW.payment_id;
   SELECT bank_transfer_id INTO transfer FROM revenue.billing_payments WHERE facility_id=f AND id=payment;
 END IF;
 SELECT m.bank_account,jsonb_array_length(t.items) INTO bank_code,expected
 FROM finance.payer_remittances t JOIN finance.cash_mappings m ON m.id=t.cash_mapping_id AND m.facility_id=t.facility_id
 WHERE t.id=transfer AND t.facility_id=f AND t.status='confirmed';
 IF NOT FOUND THEN RAISE EXCEPTION 'unconfirmed transfer' USING ERRCODE='23514'; END IF;
 IF payment IS NULL THEN
   SELECT count(*) INTO actual FROM revenue.billing_payments p
   JOIN revenue.billing_invoices i ON i.facility_id=p.facility_id AND i.id=p.invoice_id
   JOIN revenue.guarantors g ON g.facility_id=i.facility_id AND g.id=i.guarantor_id
   JOIN finance.payer_remittances t ON t.facility_id=p.facility_id AND t.id=p.bank_transfer_id
   WHERE p.facility_id=f AND p.bank_transfer_id=transfer AND lower(g.code)=lower(t.guarantor_code);
   IF actual<>expected THEN RAISE EXCEPTION 'incomplete transfer' USING ERRCODE='23514'; END IF;
 ELSE
   IF NOT EXISTS (SELECT 1 FROM finance.settlement_intents s WHERE s.facility_id=f AND s.payment_id=payment
        AND s.kind='bank_receipt' AND finance.bank_transfer_source_valid(f,s.id,bank_code)) THEN
     RAISE EXCEPTION 'transfer receipt or settlement mismatch' USING ERRCODE='23514';
   END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER transfer_complete AFTER UPDATE ON finance.payer_remittances
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.status='confirmed') EXECUTE FUNCTION finance.check_transfer_completion();
CREATE CONSTRAINT TRIGGER transfer_payment_complete AFTER INSERT OR UPDATE ON revenue.billing_payments
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.bank_transfer_id IS NOT NULL) EXECUTE FUNCTION finance.check_transfer_completion();
CREATE CONSTRAINT TRIGGER transfer_source_complete AFTER INSERT ON finance.settlement_intents
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.kind='bank_receipt') EXECUTE FUNCTION finance.check_transfer_completion();
