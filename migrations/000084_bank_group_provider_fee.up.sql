-- An explicit internally reviewed provider fee; no ledger posting or bank verification.
ALTER TABLE finance.bank_statement_groups
 ADD COLUMN fee_amount numeric(20,4) NOT NULL DEFAULT 0,
 ADD COLUMN fee_account_id uuid,
 ADD COLUMN fee_account_code text NOT NULL DEFAULT '',
 ADD COLUMN fee_evidence_ref text NOT NULL DEFAULT '',
 ADD FOREIGN KEY(fee_account_id,facility_id) REFERENCES finance.accounts(id,facility_id),
 ADD CHECK ((fee_amount=0 AND fee_account_id IS NULL AND fee_account_code='' AND fee_evidence_ref='') OR
 (fee_amount>0 AND binding_kind='receipt' AND fee_account_id IS NOT NULL AND length(btrim(fee_account_code)) BETWEEN 1 AND 64 AND length(btrim(fee_evidence_ref)) BETWEEN 10 AND 1000));
CREATE OR REPLACE FUNCTION finance.bank_statement_group_valid(gid uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM finance.bank_statement_groups g JOIN finance.bank_statement_lines l ON l.id=g.statement_id AND l.facility_id=g.facility_id AND l.account_id=g.account_id JOIN finance.cash_bank_accounts cb ON cb.id=g.account_id AND cb.facility_id=g.facility_id JOIN finance.accounts a ON a.id=cb.coa_account_id AND a.facility_id=cb.facility_id
 WHERE g.id=gid AND l.status='approved' AND l.binding_kind='none' AND ((g.binding_kind='receipt' AND l.direction='in') OR (g.binding_kind='refund' AND l.direction='out')) AND cb.kind='bank' AND cb.status='active' AND a.status='active' AND a.category='asset' AND a.normal_balance='debit'
 AND (SELECT count(*) FROM finance.bank_statement_group_members m WHERE m.group_id=g.id AND m.released_at IS NULL) BETWEEN 2 AND 50
 AND (SELECT COALESCE(sum(m.amount),0) FROM finance.bank_statement_group_members m WHERE m.group_id=g.id AND m.released_at IS NULL)-g.fee_amount=l.amount
 AND (g.fee_amount=0 OR (g.binding_kind='receipt' AND EXISTS (SELECT 1 FROM finance.accounts fee WHERE fee.id=g.fee_account_id AND fee.facility_id=g.facility_id AND fee.code=g.fee_account_code AND fee.status='active' AND fee.category='expense' AND fee.normal_balance='debit')))
 AND NOT EXISTS (SELECT 1 FROM finance.bank_statement_group_members m LEFT JOIN finance.cash_bank_receipt_bindings rb ON m.binding_kind='receipt' AND rb.id=m.binding_id AND rb.facility_id=m.facility_id AND rb.account_id=m.account_id LEFT JOIN finance.cash_bank_refund_bindings fb ON m.binding_kind='refund' AND fb.id=m.binding_id AND fb.facility_id=m.facility_id AND fb.account_id=m.account_id LEFT JOIN finance.settlement_intents si ON si.id=COALESCE(rb.settlement_id,fb.settlement_id) AND si.facility_id=m.facility_id WHERE m.group_id=g.id AND m.released_at IS NULL AND (m.binding_kind<>g.binding_kind OR COALESCE(rb.status,fb.status) IS DISTINCT FROM 'active' OR si.amount IS DISTINCT FROM m.amount OR (CASE WHEN m.binding_kind='receipt' THEN finance.bank_receipt_source_valid(m.facility_id,si.id,a.code) ELSE finance.bank_refund_source_valid(m.facility_id,si.id,a.code) END) IS NOT TRUE)));
$$;
CREATE FUNCTION finance.bank_statement_group_structural_valid(gid uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM finance.bank_statement_groups g JOIN finance.bank_statement_lines l ON l.id=g.statement_id AND l.facility_id=g.facility_id AND l.account_id=g.account_id
 WHERE g.id=gid AND l.status='approved' AND l.binding_kind='none' AND ((g.binding_kind='receipt' AND l.direction='in') OR (g.binding_kind='refund' AND l.direction='out'))
 AND (SELECT count(*) FROM finance.bank_statement_group_members m WHERE m.group_id=g.id AND m.released_at IS NULL) BETWEEN 2 AND 50
 AND (SELECT COALESCE(sum(m.amount),0) FROM finance.bank_statement_group_members m WHERE m.group_id=g.id AND m.released_at IS NULL)-g.fee_amount=l.amount
 AND NOT EXISTS (SELECT 1 FROM finance.bank_statement_group_members m WHERE m.group_id=g.id AND m.released_at IS NULL AND (m.binding_kind<>g.binding_kind OR m.facility_id<>g.facility_id OR m.account_id<>g.account_id)));
$$;
CREATE OR REPLACE FUNCTION finance.bank_statement_group_guard() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,finance AS $$
DECLARE l finance.bank_statement_lines%ROWTYPE; fee finance.accounts%ROWTYPE;
BEGIN
 SELECT * INTO l FROM finance.bank_statement_lines WHERE id=NEW.statement_id AND facility_id=NEW.facility_id AND account_id=NEW.account_id FOR SHARE;
 IF NOT FOUND OR l.status<>'approved' OR l.binding_kind<>'none' OR (NEW.binding_kind='receipt' AND l.direction<>'in') OR (NEW.binding_kind='refund' AND l.direction<>'out') THEN RAISE EXCEPTION 'approved unmatched statement required' USING ERRCODE='23514'; END IF;
 IF NEW.fee_amount>0 AND (TG_OP='INSERT' OR NEW.status IN ('submitted','approved')) THEN
  SELECT * INTO fee FROM finance.accounts WHERE id=NEW.fee_account_id AND facility_id=NEW.facility_id FOR SHARE;
  IF NOT FOUND OR fee.status<>'active' OR fee.category<>'expense' OR fee.normal_balance<>'debit' OR fee.code IS DISTINCT FROM NEW.fee_account_code THEN RAISE EXCEPTION 'active expense COA required' USING ERRCODE='23514'; END IF;
 END IF;
 IF TG_OP='INSERT' THEN IF NEW.status<>'draft' OR NEW.version<>1 OR NEW.created_by<>NEW.last_edited_by THEN RAISE EXCEPTION 'expected group draft' USING ERRCODE='23514'; END IF; RETURN NEW; END IF;
 IF ROW(NEW.id,NEW.facility_id,NEW.account_id,NEW.statement_id,NEW.binding_kind,NEW.created_by,NEW.last_edited_by,NEW.created_at,NEW.fee_amount,NEW.fee_account_id,NEW.fee_account_code,NEW.fee_evidence_ref) IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.account_id,OLD.statement_id,OLD.binding_kind,OLD.created_by,OLD.last_edited_by,OLD.created_at,OLD.fee_amount,OLD.fee_account_id,OLD.fee_account_code,OLD.fee_evidence_ref) OR NEW.version<>OLD.version+1 OR NOT (OLD.status='draft' AND NEW.status IN ('submitted','cancelled') OR OLD.status='submitted' AND NEW.status IN ('draft','approved') OR OLD.status='approved' AND NEW.status='voided') THEN RAISE EXCEPTION 'invalid group transition' USING ERRCODE='23514'; END IF;
 IF OLD.status='submitted' AND NEW.status='approved' AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN RAISE EXCEPTION 'submission immutable' USING ERRCODE='23514'; END IF;
 IF OLD.status='approved' AND NEW.status='voided' AND ROW(NEW.submitted_by,NEW.reviewed_by,NEW.reviewed_at) IS DISTINCT FROM ROW(OLD.submitted_by,OLD.reviewed_by,OLD.reviewed_at) THEN RAISE EXCEPTION 'review immutable' USING ERRCODE='23514'; END IF;
 IF NEW.status IN ('submitted','approved') AND NOT finance.bank_statement_group_valid(NEW.id) THEN RAISE EXCEPTION 'group sources or total invalid' USING ERRCODE='23514'; END IF;
 IF NEW.status IN ('cancelled','voided') THEN UPDATE finance.bank_statement_group_members SET released_at=now() WHERE group_id=NEW.id AND released_at IS NULL; END IF;
 RETURN NEW;
END $$;

-- Structural validity remains enforceable if a fee account is retired; return/cancel/void must not trap claims.
CREATE OR REPLACE FUNCTION finance.bank_statement_group_deferred() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF EXISTS(SELECT 1 FROM finance.bank_statement_groups WHERE id=NEW.id AND status IN ('draft','submitted','approved')) AND NOT finance.bank_statement_group_structural_valid(NEW.id) THEN RAISE EXCEPTION 'group sources or total invalid' USING ERRCODE='23514'; END IF; RETURN NULL; END $$;
CREATE OR REPLACE FUNCTION finance.bank_statement_group_member_deferred() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF EXISTS(SELECT 1 FROM finance.bank_statement_groups WHERE id=NEW.group_id AND status IN ('draft','submitted','approved')) AND NOT finance.bank_statement_group_structural_valid(NEW.group_id) THEN RAISE EXCEPTION 'group sources or total invalid' USING ERRCODE='23514'; END IF; RETURN NULL; END $$;
GRANT EXECUTE ON FUNCTION finance.bank_statement_group_structural_valid(uuid) TO aluraya_runtime;
