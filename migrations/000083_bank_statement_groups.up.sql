-- Claims unify live single and grouped source usage; historic statements remain unchanged.
CREATE TABLE finance.bank_binding_claims (
 facility_id uuid NOT NULL, binding_kind text NOT NULL CHECK(binding_kind IN ('receipt','refund')), binding_id uuid NOT NULL,
 owner_type text NOT NULL CHECK(owner_type IN ('statement','group')), owner_id uuid NOT NULL,
 PRIMARY KEY(facility_id,binding_kind,binding_id)
);
INSERT INTO finance.bank_binding_claims
 SELECT facility_id,binding_kind,COALESCE(receipt_binding_id,refund_binding_id),'statement',id
 FROM finance.bank_statement_lines WHERE status IN ('draft','submitted','approved') AND binding_kind IN ('receipt','refund');
REVOKE ALL ON finance.bank_binding_claims FROM PUBLIC,aluraya_runtime;
CREATE FUNCTION finance.statement_binding_claim_guard() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,finance AS $$
DECLARE oldkind text; oldid uuid; newkind text; newid uuid;
BEGIN
 IF TG_OP='UPDATE' AND OLD.status IN ('draft','submitted','approved') AND OLD.binding_kind IN ('receipt','refund') THEN oldkind:=OLD.binding_kind; oldid:=COALESCE(OLD.receipt_binding_id,OLD.refund_binding_id); END IF;
 IF NEW.status IN ('draft','submitted','approved') AND NEW.binding_kind IN ('receipt','refund') THEN newkind:=NEW.binding_kind; newid:=COALESCE(NEW.receipt_binding_id,NEW.refund_binding_id); END IF;
 IF ROW(oldkind,oldid) IS DISTINCT FROM ROW(newkind,newid) THEN
  IF oldid IS NOT NULL THEN DELETE FROM finance.bank_binding_claims WHERE facility_id=OLD.facility_id AND binding_kind=oldkind AND binding_id=oldid AND owner_type='statement' AND owner_id=OLD.id; END IF;
  IF newid IS NOT NULL THEN INSERT INTO finance.bank_binding_claims VALUES(NEW.facility_id,newkind,newid,'statement',NEW.id); END IF;
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.statement_binding_claim_guard() FROM PUBLIC;
CREATE TRIGGER statement_binding_claim_guard BEFORE INSERT OR UPDATE ON finance.bank_statement_lines FOR EACH ROW EXECUTE FUNCTION finance.statement_binding_claim_guard();
ALTER TABLE finance.bank_statement_lines ADD CONSTRAINT bank_statement_group_reference UNIQUE(id,facility_id,account_id,status);
CREATE TABLE finance.bank_statement_groups (
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,account_id uuid NOT NULL,statement_id uuid NOT NULL,
 binding_kind text NOT NULL CHECK(binding_kind IN ('receipt','refund')),
 status text NOT NULL CHECK(status IN ('draft','submitted','approved','cancelled','voided')),version bigint NOT NULL CHECK(version>0),
 created_by uuid NOT NULL REFERENCES iam.users(id),last_edited_by uuid NOT NULL REFERENCES iam.users(id),submitted_by uuid REFERENCES iam.users(id),reviewed_by uuid REFERENCES iam.users(id),reviewed_at timestamptz,voided_by uuid REFERENCES iam.users(id),voided_at timestamptz,decision_reason text NOT NULL DEFAULT '',created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 statement_active_status text GENERATED ALWAYS AS (CASE WHEN status IN ('draft','submitted','approved') THEN 'approved'::text ELSE NULL::text END) STORED,
 UNIQUE(id,facility_id), FOREIGN KEY(statement_id,facility_id,account_id,statement_active_status) REFERENCES finance.bank_statement_lines(id,facility_id,account_id,status),
 CHECK((status='draft' AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND decision_reason='') OR
 (status='submitted' AND submitted_by IS NOT NULL AND reviewed_by IS NULL AND reviewed_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND decision_reason='') OR
 (status='approved' AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND reviewed_by<>created_by AND reviewed_by<>last_edited_by AND reviewed_by<>submitted_by AND voided_by IS NULL AND voided_at IS NULL AND decision_reason='') OR
 (status='cancelled' AND submitted_by IS NULL AND reviewed_by IS NULL AND reviewed_at IS NULL AND voided_by IS NULL AND voided_at IS NULL AND length(btrim(decision_reason)) BETWEEN 10 AND 1000) OR
 (status='voided' AND submitted_by IS NOT NULL AND reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL AND voided_by IS NOT NULL AND voided_at IS NOT NULL AND voided_by<>reviewed_by AND voided_by<>created_by AND voided_by<>last_edited_by AND voided_by<>submitted_by AND length(btrim(decision_reason)) BETWEEN 10 AND 1000))
);
CREATE UNIQUE INDEX bank_statement_one_live_group ON finance.bank_statement_groups(facility_id,statement_id) WHERE status IN ('draft','submitted','approved');
CREATE TABLE finance.bank_statement_group_members (
 group_id uuid NOT NULL,facility_id uuid NOT NULL,account_id uuid NOT NULL,binding_kind text NOT NULL CHECK(binding_kind IN ('receipt','refund')),binding_id uuid NOT NULL,
 receipt_binding_id uuid,refund_binding_id uuid,amount numeric(20,4) NOT NULL CHECK(amount>0),released_at timestamptz,
 active_status text GENERATED ALWAYS AS (CASE WHEN released_at IS NULL THEN 'active'::text ELSE NULL::text END) STORED,
 PRIMARY KEY(group_id,binding_kind,binding_id),FOREIGN KEY(group_id,facility_id) REFERENCES finance.bank_statement_groups(id,facility_id),
 FOREIGN KEY(receipt_binding_id,facility_id,account_id,active_status) REFERENCES finance.cash_bank_receipt_bindings(id,facility_id,account_id,status),
 FOREIGN KEY(refund_binding_id,facility_id,account_id,active_status) REFERENCES finance.cash_bank_refund_bindings(id,facility_id,account_id,status),
 CHECK((binding_kind='receipt' AND receipt_binding_id=binding_id AND refund_binding_id IS NULL) OR (binding_kind='refund' AND refund_binding_id=binding_id AND receipt_binding_id IS NULL))
);
CREATE TABLE finance.bank_statement_group_history(id uuid PRIMARY KEY,group_id uuid NOT NULL,facility_id uuid NOT NULL,version bigint NOT NULL,action text NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),reason text NOT NULL DEFAULT '',snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),created_at timestamptz NOT NULL,UNIQUE(group_id,version),FOREIGN KEY(group_id,facility_id) REFERENCES finance.bank_statement_groups(id,facility_id));
CREATE TABLE finance.bank_statement_group_requests(facility_id uuid NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),request_key uuid NOT NULL,payload_hash text NOT NULL CHECK(payload_hash ~ '^[a-f0-9]{64}$'),group_id uuid NOT NULL,PRIMARY KEY(facility_id,actor_id,request_key),FOREIGN KEY(group_id,facility_id) REFERENCES finance.bank_statement_groups(id,facility_id));
CREATE FUNCTION finance.bank_group_member_guard() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,finance AS $$
DECLARE g finance.bank_statement_groups%ROWTYPE; coa text; sid uuid; source_amount numeric; ok boolean;
BEGIN
 IF TG_OP='INSERT' THEN
  SELECT * INTO g FROM finance.bank_statement_groups WHERE id=NEW.group_id AND facility_id=NEW.facility_id AND account_id=NEW.account_id FOR UPDATE;
  IF NOT FOUND OR g.status<>'draft' OR g.binding_kind<>NEW.binding_kind OR NEW.released_at IS NOT NULL THEN RAISE EXCEPTION 'invalid group member' USING ERRCODE='23514'; END IF;
  SELECT a.code INTO coa FROM finance.cash_bank_accounts cb JOIN finance.accounts a ON a.id=cb.coa_account_id AND a.facility_id=cb.facility_id WHERE cb.id=NEW.account_id AND cb.facility_id=NEW.facility_id AND cb.kind='bank' AND cb.status='active' AND a.status='active' AND a.category='asset' AND a.normal_balance='debit' FOR SHARE OF cb,a;
  IF coa IS NULL THEN RAISE EXCEPTION 'active bank COA required' USING ERRCODE='23514'; END IF;
  IF NEW.binding_kind='receipt' THEN SELECT settlement_id INTO sid FROM finance.cash_bank_receipt_bindings WHERE id=NEW.binding_id AND facility_id=NEW.facility_id AND account_id=NEW.account_id AND status='active' FOR SHARE; ok:=finance.bank_receipt_source_valid(NEW.facility_id,sid,coa);
  ELSE SELECT settlement_id INTO sid FROM finance.cash_bank_refund_bindings WHERE id=NEW.binding_id AND facility_id=NEW.facility_id AND account_id=NEW.account_id AND status='active' FOR SHARE; ok:=finance.bank_refund_source_valid(NEW.facility_id,sid,coa); END IF;
  SELECT amount INTO source_amount FROM finance.settlement_intents WHERE id=sid AND facility_id=NEW.facility_id;
  IF ok IS NOT TRUE OR source_amount IS DISTINCT FROM NEW.amount THEN RAISE EXCEPTION 'source mismatch' USING ERRCODE='23514'; END IF;
  INSERT INTO finance.bank_binding_claims VALUES(NEW.facility_id,NEW.binding_kind,NEW.binding_id,'group',NEW.group_id);
  RETURN NEW;
 END IF;
 IF TG_OP='UPDATE' AND OLD.released_at IS NULL AND NEW.released_at IS NOT NULL AND ROW(NEW.group_id,NEW.facility_id,NEW.account_id,NEW.binding_kind,NEW.binding_id,NEW.receipt_binding_id,NEW.refund_binding_id,NEW.amount) IS NOT DISTINCT FROM ROW(OLD.group_id,OLD.facility_id,OLD.account_id,OLD.binding_kind,OLD.binding_id,OLD.receipt_binding_id,OLD.refund_binding_id,OLD.amount) THEN
  DELETE FROM finance.bank_binding_claims WHERE facility_id=OLD.facility_id AND binding_kind=OLD.binding_kind AND binding_id=OLD.binding_id AND owner_type='group' AND owner_id=OLD.group_id; RETURN NEW;
 END IF;
 RAISE EXCEPTION 'immutable group member' USING ERRCODE='23514';
END $$;
REVOKE ALL ON FUNCTION finance.bank_group_member_guard() FROM PUBLIC;
CREATE TRIGGER bank_group_member_guard BEFORE INSERT OR UPDATE OR DELETE ON finance.bank_statement_group_members FOR EACH ROW EXECUTE FUNCTION finance.bank_group_member_guard();
CREATE FUNCTION finance.bank_statement_group_valid(gid uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM finance.bank_statement_groups g JOIN finance.bank_statement_lines l ON l.id=g.statement_id AND l.facility_id=g.facility_id AND l.account_id=g.account_id JOIN finance.cash_bank_accounts cb ON cb.id=g.account_id AND cb.facility_id=g.facility_id JOIN finance.accounts a ON a.id=cb.coa_account_id AND a.facility_id=cb.facility_id
 WHERE g.id=gid AND l.status='approved' AND l.binding_kind='none' AND ((g.binding_kind='receipt' AND l.direction='in') OR (g.binding_kind='refund' AND l.direction='out')) AND cb.kind='bank' AND cb.status='active' AND a.status='active' AND a.category='asset' AND a.normal_balance='debit'
 AND (SELECT count(*) FROM finance.bank_statement_group_members m WHERE m.group_id=g.id AND m.released_at IS NULL) BETWEEN 2 AND 50
 AND (SELECT COALESCE(sum(m.amount),0) FROM finance.bank_statement_group_members m WHERE m.group_id=g.id AND m.released_at IS NULL)=l.amount
 AND NOT EXISTS (SELECT 1 FROM finance.bank_statement_group_members m LEFT JOIN finance.cash_bank_receipt_bindings rb ON m.binding_kind='receipt' AND rb.id=m.binding_id AND rb.facility_id=m.facility_id AND rb.account_id=m.account_id LEFT JOIN finance.cash_bank_refund_bindings fb ON m.binding_kind='refund' AND fb.id=m.binding_id AND fb.facility_id=m.facility_id AND fb.account_id=m.account_id LEFT JOIN finance.settlement_intents si ON si.id=COALESCE(rb.settlement_id,fb.settlement_id) AND si.facility_id=m.facility_id WHERE m.group_id=g.id AND m.released_at IS NULL AND (m.binding_kind<>g.binding_kind OR COALESCE(rb.status,fb.status) IS DISTINCT FROM 'active' OR si.amount IS DISTINCT FROM m.amount OR (CASE WHEN m.binding_kind='receipt' THEN finance.bank_receipt_source_valid(m.facility_id,si.id,a.code) ELSE finance.bank_refund_source_valid(m.facility_id,si.id,a.code) END) IS NOT TRUE)));
$$;
CREATE FUNCTION finance.bank_statement_group_guard() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,finance AS $$
DECLARE l finance.bank_statement_lines%ROWTYPE;
BEGIN
 SELECT * INTO l FROM finance.bank_statement_lines WHERE id=NEW.statement_id AND facility_id=NEW.facility_id AND account_id=NEW.account_id FOR SHARE;
 IF NOT FOUND OR l.status<>'approved' OR l.binding_kind<>'none' OR (NEW.binding_kind='receipt' AND l.direction<>'in') OR (NEW.binding_kind='refund' AND l.direction<>'out') THEN RAISE EXCEPTION 'approved unmatched statement required' USING ERRCODE='23514'; END IF;
 IF TG_OP='INSERT' THEN IF NEW.status<>'draft' OR NEW.version<>1 OR NEW.created_by<>NEW.last_edited_by THEN RAISE EXCEPTION 'expected group draft' USING ERRCODE='23514'; END IF; RETURN NEW; END IF;
 IF ROW(NEW.id,NEW.facility_id,NEW.account_id,NEW.statement_id,NEW.binding_kind,NEW.created_by,NEW.last_edited_by,NEW.created_at) IS DISTINCT FROM ROW(OLD.id,OLD.facility_id,OLD.account_id,OLD.statement_id,OLD.binding_kind,OLD.created_by,OLD.last_edited_by,OLD.created_at) OR NEW.version<>OLD.version+1 OR NOT (OLD.status='draft' AND NEW.status IN ('submitted','cancelled') OR OLD.status='submitted' AND NEW.status IN ('draft','approved') OR OLD.status='approved' AND NEW.status='voided') THEN RAISE EXCEPTION 'invalid group transition' USING ERRCODE='23514'; END IF;
 IF OLD.status='submitted' AND NEW.status='approved' AND NEW.submitted_by IS DISTINCT FROM OLD.submitted_by THEN RAISE EXCEPTION 'submission immutable' USING ERRCODE='23514'; END IF;
 IF OLD.status='approved' AND NEW.status='voided' AND ROW(NEW.submitted_by,NEW.reviewed_by,NEW.reviewed_at) IS DISTINCT FROM ROW(OLD.submitted_by,OLD.reviewed_by,OLD.reviewed_at) THEN RAISE EXCEPTION 'review immutable' USING ERRCODE='23514'; END IF;
 IF NEW.status IN ('submitted','approved') AND NOT finance.bank_statement_group_valid(NEW.id) THEN RAISE EXCEPTION 'group sources or total invalid' USING ERRCODE='23514'; END IF;
 IF NEW.status IN ('cancelled','voided') THEN UPDATE finance.bank_statement_group_members SET released_at=now() WHERE group_id=NEW.id AND released_at IS NULL; END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION finance.bank_statement_group_guard() FROM PUBLIC;
CREATE TRIGGER bank_statement_group_guard BEFORE INSERT OR UPDATE ON finance.bank_statement_groups FOR EACH ROW EXECUTE FUNCTION finance.bank_statement_group_guard();
CREATE FUNCTION finance.bank_statement_group_deferred() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF EXISTS(SELECT 1 FROM finance.bank_statement_groups WHERE id=NEW.id AND status IN ('draft','submitted','approved')) AND NOT finance.bank_statement_group_valid(NEW.id) THEN RAISE EXCEPTION 'group sources or total invalid' USING ERRCODE='23514'; END IF; RETURN NULL; END $$;
CREATE CONSTRAINT TRIGGER bank_statement_group_deferred AFTER INSERT OR UPDATE ON finance.bank_statement_groups DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION finance.bank_statement_group_deferred();
GRANT SELECT,INSERT,UPDATE ON finance.bank_statement_groups TO aluraya_runtime;
GRANT SELECT,INSERT ON finance.bank_statement_group_members,finance.bank_statement_group_history,finance.bank_statement_group_requests TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON finance.bank_statement_groups FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON finance.bank_statement_group_members,finance.bank_statement_group_history,finance.bank_statement_group_requests FROM aluraya_runtime;

CREATE FUNCTION finance.bank_statement_group_member_deferred() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF EXISTS(SELECT 1 FROM finance.bank_statement_groups WHERE id=NEW.group_id AND status IN ('draft','submitted','approved')) AND NOT finance.bank_statement_group_valid(NEW.group_id) THEN RAISE EXCEPTION 'group sources or total invalid' USING ERRCODE='23514'; END IF; RETURN NULL; END $$;
CREATE CONSTRAINT TRIGGER bank_statement_group_member_deferred AFTER INSERT OR UPDATE ON finance.bank_statement_group_members DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION finance.bank_statement_group_member_deferred();
GRANT EXECUTE ON FUNCTION finance.bank_statement_group_valid(uuid) TO aluraya_runtime;
