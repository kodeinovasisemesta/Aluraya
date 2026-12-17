-- PO receipts have a firm price. Keep the manual, corrected-cost path for
-- pre-existing receipts without a PO, including their original reservations.
CREATE FUNCTION finance.check_po_valuation() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF EXISTS (SELECT FROM supply.procurement_receipts p
   WHERE p.facility_id=NEW.facility_id AND p.receipt_id=NEW.movement_id
     AND (p.kind<>'inventory' OR p.amount IS DISTINCT FROM NEW.amount OR p.quantity IS DISTINCT FROM NEW.delta)) THEN
   RAISE EXCEPTION 'valuation differs from order' USING ERRCODE='23514',CONSTRAINT='po_valuation';
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.check_po_valuation() FROM PUBLIC;
-- Runs after guard_inventory_valuation has derived the quantity.
CREATE TRIGGER match_po_valuation BEFORE INSERT OR UPDATE ON finance.inventory_valuations
 FOR EACH ROW EXECUTE FUNCTION finance.check_po_valuation();

-- One unique reservation key for both inventory movements and serialized goods.
-- Use typed foreign keys so a claim must still refer to an actual valuation
-- or to the asset card for this exact receipt in this facility.
ALTER TABLE finance.fixed_asset_documents
 ADD CONSTRAINT asset_claim_key UNIQUE(facility_id,id,receipt_id);
ALTER TABLE finance.supplier_receipt_claims
 DROP CONSTRAINT supplier_receipt_claims_facility_id_movement_id_fkey,
 ADD COLUMN asset_card_id uuid,
 ADD COLUMN stock_movement_id uuid GENERATED ALWAYS AS
   (CASE WHEN asset_card_id IS NULL THEN movement_id END) STORED,
 ADD FOREIGN KEY(facility_id,stock_movement_id) REFERENCES finance.inventory_valuations(facility_id,movement_id),
 ADD FOREIGN KEY(facility_id,asset_card_id,movement_id) REFERENCES finance.fixed_asset_documents(facility_id,id,receipt_id);

CREATE OR REPLACE FUNCTION finance.track_supplier_document() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 INSERT INTO finance.supplier_requests VALUES
    (NEW.facility_id,COALESCE(NEW.reviewed_by,NEW.created_by),NEW.request_key,NEW.request_hash,NEW.id);
 IF NEW.status='submitted' THEN
   INSERT INTO finance.supplier_receipt_claims(facility_id,movement_id,document_id,asset_card_id)
    SELECT NEW.facility_id,m.id,NEW.id,a.id
    FROM unnest(NEW.movement_ids) m(id)
    LEFT JOIN finance.fixed_asset_documents a ON a.facility_id=NEW.facility_id
      AND a.receipt_id=m.id AND a.status='approved';
 ELSIF NEW.status='returned' OR NEW.kind='price_correction' THEN
   DELETE FROM finance.supplier_receipt_claims WHERE facility_id=NEW.facility_id AND document_id=NEW.id;
 END IF;
 RETURN NULL;
END $$;

ALTER VIEW finance.supplier_receipts RENAME TO stock_supplier_receipts;
REVOKE ALL ON finance.stock_supplier_receipts FROM PUBLIC,aluraya_runtime;
CREATE VIEW finance.supplier_receipts AS
 SELECT v.facility_id,v.movement_id,v.inventory_account_id,v.offset_account_id,
   v.inventory_account,v.clearing_account,v.item_code,v.item_name,v.batch_code,
   v.location_code,v.occurred_at,v.delta,v.amount,(v.can_correct AND p.receipt_id IS NULL) AS can_correct,
   p.po_number,p.receipt_number,p.supplier_code,p.supplier_name,p.kind AS purchase_kind,p.unit_price
 FROM finance.stock_supplier_receipts v LEFT JOIN supply.procurement_receipts p
   ON p.facility_id=v.facility_id AND p.receipt_id=v.movement_id
 WHERE p.receipt_id IS NULL OR (p.kind='inventory' AND v.amount=p.amount AND v.delta=p.quantity)
 UNION ALL
 SELECT p.facility_id,p.receipt_id,a.asset_account_id,a.opening_account_id,
   ia.code,ca.code,p.item_code,p.item_name,p.batch_code,p.location_code,p.occurred_at,p.quantity,a.cost,false,
   p.po_number,p.receipt_number,p.supplier_code,p.supplier_name,p.kind,p.unit_price
 FROM supply.procurement_receipts p
 JOIN finance.fixed_asset_documents a ON a.facility_id=p.facility_id AND a.receipt_id=p.receipt_id
   AND a.status='approved' AND a.cost=p.amount
 JOIN finance.accounts ia ON ia.facility_id=p.facility_id AND ia.id=a.asset_account_id
 JOIN finance.accounts ca ON ca.facility_id=p.facility_id AND ca.id=a.opening_account_id
 WHERE p.kind='asset' AND NOT EXISTS (SELECT FROM finance.supplier_receipt_claims c
     WHERE c.facility_id=p.facility_id AND c.movement_id=p.receipt_id);
GRANT SELECT ON finance.supplier_receipts TO aluraya_runtime;

-- guard_supplier_document already locks inventory, checks every receipt, the
-- common clearing account and exact total. Attach the immutable PO references
-- after that guard and before the original approval / settlement lifecycle.
CREATE FUNCTION finance.match_supplier_procurement() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 n integer;
 snapshots jsonb;
BEGIN
 SELECT count(*),jsonb_agg(jsonb_build_object(
    'movement_id',p.receipt_id,'item_code',p.item_code,'batch_code',p.batch_code,
    'amount',p.amount::text,'po_number',p.po_number,'receipt_number',p.receipt_number,
    'purchase_kind',p.kind,'quantity',p.quantity::text,'unit_price',p.unit_price::text)
    ORDER BY p.receipt_id)
 INTO n,snapshots
 FROM supply.procurement_receipts p WHERE p.facility_id=NEW.facility_id AND p.receipt_id=ANY(NEW.movement_ids)
   AND p.supplier_code=NEW.supplier_code AND p.supplier_name=NEW.supplier_name;
 IF n=0 AND NOT EXISTS (SELECT FROM supply.procurement_receipts p
   WHERE p.facility_id=NEW.facility_id AND p.receipt_id=ANY(NEW.movement_ids)) THEN
   RETURN NEW;
 END IF;
 IF n<>cardinality(NEW.movement_ids) THEN
   RAISE EXCEPTION 'wrong supplier or mixed receipts' USING ERRCODE='23514',CONSTRAINT='po_supplier_mismatch';
 END IF;
 NEW.receipts:=snapshots;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.match_supplier_procurement() FROM PUBLIC;
CREATE TRIGGER match_supplier_procurement BEFORE INSERT ON finance.supplier_documents
 FOR EACH ROW WHEN (NEW.kind='supplier_invoice') EXECUTE FUNCTION finance.match_supplier_procurement();

-- Depreciation can end before the vendor invoice is received. Protect the
-- clearing account even when the ordinary asset schedule is already complete.
CREATE FUNCTION finance.guard_unbilled_asset_account() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF EXISTS (SELECT FROM finance.fixed_asset_documents a
   WHERE a.facility_id=OLD.facility_id AND a.opening_account_id=OLD.id
   AND a.receipt_id IS NOT NULL AND a.status='approved'
   AND NOT EXISTS (SELECT FROM finance.supplier_documents d
     WHERE d.facility_id=a.facility_id AND d.kind='supplier_invoice'
       AND d.status='approved' AND d.movement_ids @> ARRAY[a.receipt_id])) THEN
   RAISE EXCEPTION 'uninvoiced purchased asset' USING ERRCODE='23514',CONSTRAINT='supplier_account_in_use';
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.guard_unbilled_asset_account() FROM PUBLIC;
CREATE TRIGGER guard_unbilled_asset_account BEFORE UPDATE ON finance.accounts
 FOR EACH ROW WHEN (OLD.status='active' AND NEW.status='retired')
 EXECUTE FUNCTION finance.guard_unbilled_asset_account();
