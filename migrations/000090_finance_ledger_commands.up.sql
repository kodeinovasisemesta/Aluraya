-- The runtime still has no INSERT, UPDATE or DELETE privilege on the ledger.
-- These commands derive every amount, date and account from an approved record.
-- Identity binds the session hash for this transaction only.
CREATE FUNCTION finance.authorize_ledger_command(f uuid, actor uuid, permission_code text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF permission_code IS NULL OR permission_code NOT IN ('finance.post','finance.reverse') THEN
    RAISE EXCEPTION 'unknown ledger permission' USING ERRCODE='42501';
  END IF;
  PERFORM 1 FROM iam.users u
    JOIN iam.roles r ON r.code = u.role
    JOIN iam.sessions s ON s.user_id = u.id
    WHERE u.facility_id=f AND u.id=actor AND u.active AND u.mfa_secret <> ''
      AND r.code='finance_poster' AND r.system AND r.active
      AND (u.permissions IS NULL OR (u.permissions @> jsonb_build_array(permission_code,'finance.read')))
      AND s.token_hash=current_setting('aluraya.session_hash',true)
      AND s.mfa_authenticated AND s.expires_at>clock_timestamp()
    FOR SHARE OF u,r,s;
  IF NOT FOUND THEN RAISE EXCEPTION 'verified posting session required' USING ERRCODE='42501'; END IF;
END;
$$;
REVOKE ALL ON FUNCTION finance.authorize_ledger_command FROM PUBLIC;
GRANT EXECUTE ON FUNCTION finance.authorize_ledger_command TO aluraya_runtime;

CREATE FUNCTION finance.post_receipt(f uuid, actor uuid, k uuid)
RETURNS SETOF finance.native_post_requests LANGUAGE plpgsql SECURITY DEFINER
SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  PERFORM finance.authorize_ledger_command(f,actor,'finance.post');
  RETURN QUERY SELECT * FROM finance.native_post_requests
    WHERE facility_id=f AND actor_id=actor AND request_key=k;
END;
$$;

-- Corrections originating in Billing and manual ledger reversals must not
-- both negate one source. The commands check again under the facility owner
-- lock, even when a proposal was approved before the source was corrected.
CREATE FUNCTION finance.ledger_correction_conflict(f uuid, source_family text, src uuid, reversing boolean)
RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
 WITH corrections AS (
   SELECT i.id,i.reversal_of_intent_id AS original
     FROM finance.posting_intents i WHERE source_family='intent' AND i.facility_id=f
       AND i.reversal_of_intent_id IS NOT NULL AND (i.reversal_of_intent_id=src OR i.id=src)
   UNION ALL
   SELECT i.id,i.reversal_of_intent_id AS original
     FROM finance.settlement_intents i WHERE source_family='settlement' AND i.facility_id=f
       AND i.reversal_of_intent_id IS NOT NULL AND (i.reversal_of_intent_id=src OR i.id=src)
 )
 SELECT EXISTS (
   SELECT 1 FROM corrections c
   WHERE (reversing AND c.original=src)
      OR (NOT reversing AND c.id=src AND EXISTS (
        SELECT 1 FROM finance.native_ledger_entries e
        JOIN finance.native_ledger_reversals r ON r.original_entry_id=e.id AND r.facility_id=e.facility_id
        WHERE e.facility_id=f AND e.source_kind=source_family AND e.source_id=c.original))
 )
$$;
REVOKE ALL ON FUNCTION finance.ledger_correction_conflict FROM PUBLIC;
GRANT EXECUTE ON FUNCTION finance.ledger_correction_conflict TO aluraya_runtime;

CREATE FUNCTION finance.book_journal(f uuid, actor uuid, doc uuid, expected bigint,
  k uuid, payload text, entry uuid, binding uuid, request_ref text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE j finance.journals%ROWTYPE; o finance.gl_owner_decisions%ROWTYPE;
BEGIN
  PERFORM finance.authorize_ledger_command(f,actor,'finance.post');
  SELECT * INTO STRICT o FROM finance.gl_owner_decisions
    WHERE facility_id=f AND mode='native' AND status='approved' FOR UPDATE;
  PERFORM 1 FROM finance.periods WHERE facility_id=f AND
    id=(SELECT period_id FROM finance.journals WHERE facility_id=f AND id=doc) FOR UPDATE;
  SELECT * INTO STRICT j FROM finance.journals WHERE facility_id=f AND id=doc FOR UPDATE;
  IF j.status<>'approved' OR j.version IS DISTINCT FROM expected OR j.reviewed_by IS NULL
     OR j.submitted_by IS NULL OR actor IN (j.created_by,j.last_edited_by,j.submitted_by,j.reviewed_by)
     OR j.accounting_date>(clock_timestamp() AT TIME ZONE 'Asia/Jakarta')::date THEN
    RAISE EXCEPTION 'journal not eligible for posting' USING ERRCODE='23514';
  END IF;
  IF finance.ledger_correction_conflict(f,j.source_kind,j.source_id,false) THEN
    RAISE EXCEPTION 'source reversed in native ledger' USING ERRCODE='23514',CONSTRAINT='ledger_correction_conflict';
  END IF;
  INSERT INTO finance.gl_owner_bindings(id,facility_id,owner_id,owner_version,mode,binding_kind,source_kind,source_id,created_at)
    VALUES(binding,f,o.id,o.version,'native','native_posting',j.source_kind,j.source_id,now());
  INSERT INTO finance.native_ledger_entries(id,facility_id,journal_id,binding_id,owner_id,owner_version,
    source_kind,source_id,period_id,accounting_date,currency,total_dr,total_cr,lines,created_at)
    VALUES(entry,f,j.id,binding,o.id,o.version,j.source_kind,j.source_id,j.period_id,
           j.accounting_date,j.currency,j.total_dr,j.total_cr,j.lines,now());
  INSERT INTO finance.native_post_requests(facility_id,actor_id,request_key,payload_hash,journal_id,entry_id,created_at)
    VALUES(f,actor,k,payload,j.id,entry,now());
  INSERT INTO audit.events(id,actor_id,facility_id,action,object_type,object_id,request_id,outcome)
    VALUES(gen_random_uuid(),actor,f,'finance.native_ledger.post','finance_native_ledger',entry,request_ref,'success');
END;
$$;

CREATE FUNCTION finance.book_reversal(f uuid, actor uuid, doc uuid, expected bigint,
  k uuid, payload text, reversal uuid, request_ref text)
RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE p finance.reversal_proposals%ROWTYPE; original finance.native_ledger_entries%ROWTYPE;
  reversed jsonb; native_key uuid:=gen_random_uuid();
BEGIN
  PERFORM finance.authorize_ledger_command(f,actor,'finance.reverse');
  PERFORM 1 FROM finance.gl_owner_decisions WHERE facility_id=f AND mode='native' AND status='approved' FOR UPDATE;
  PERFORM 1 FROM finance.periods WHERE facility_id=f AND
    id=(SELECT period_id FROM finance.reversal_proposals WHERE facility_id=f AND id=doc) FOR UPDATE;
  SELECT * INTO STRICT p FROM finance.reversal_proposals WHERE facility_id=f AND id=doc FOR UPDATE;
  IF p.status<>'approved' OR p.version IS DISTINCT FROM expected OR p.reviewed_by IS NULL
     OR p.submitted_by IS NULL OR actor IN (p.created_by,p.last_edited_by,p.submitted_by,p.reviewed_by)
     OR p.accounting_date>(clock_timestamp() AT TIME ZONE 'Asia/Jakarta')::date THEN
    RAISE EXCEPTION 'proposal not eligible for execution' USING ERRCODE='23514';
  END IF;
  SELECT * INTO STRICT original FROM finance.native_ledger_entries WHERE facility_id=f AND id=p.entry_id;
  IF finance.ledger_correction_conflict(f,original.source_kind,original.source_id,true) THEN
    RAISE EXCEPTION 'source has a correction' USING ERRCODE='23514',CONSTRAINT='ledger_correction_conflict';
  END IF;
  SELECT jsonb_agg((x.value - 'dr' - 'cr') || jsonb_build_object('dr',x.value->'cr','cr',x.value->'dr') ORDER BY x.ordinality)
    INTO reversed FROM jsonb_array_elements(original.lines) WITH ORDINALITY x(value,ordinality);
  INSERT INTO finance.native_ledger_reversals(id,facility_id,original_entry_id,owner_id,owner_version,binding_id,
    period_id,accounting_date,currency,total_dr,total_cr,lines,reason,evidence_ref,actor_id,created_at)
    VALUES(reversal,f,original.id,original.owner_id,original.owner_version,original.binding_id,p.period_id,
           p.accounting_date,original.currency,original.total_cr,original.total_dr,reversed,p.reason,p.evidence_ref,actor,now());
  INSERT INTO finance.native_reversal_requests(facility_id,actor_id,request_key,payload_hash,original_entry_id,reversal_id,created_at)
    VALUES(f,actor,native_key,payload,original.id,reversal,now());
  INSERT INTO finance.reversal_proposal_executions(id,facility_id,proposal_id,proposal_version,reversal_id,actor_id,request_key,native_request_key,payload_hash,created_at)
    VALUES(gen_random_uuid(),f,p.id,p.version,reversal,actor,k,native_key,payload,now());
  INSERT INTO audit.events(id,actor_id,facility_id,action,object_type,object_id,request_id,outcome)
    VALUES(gen_random_uuid(),actor,f,'finance.native_ledger.reversal','finance_native_reversal',reversal,request_ref,'success'),
          (gen_random_uuid(),actor,f,'finance.reversal_proposal.execution','finance_reversal_proposal',p.id,request_ref,'success');
END;
$$;

REVOKE ALL ON FUNCTION finance.post_receipt, finance.book_journal, finance.book_reversal FROM PUBLIC;
GRANT EXECUTE ON FUNCTION finance.post_receipt, finance.book_journal, finance.book_reversal TO aluraya_runtime;
