-- Keep migration14 immutable. Tighten its native-pending JSON line boundary:
-- SQL UNKNOWN must never treat missing/null evidence as valid accounting data.
CREATE OR REPLACE FUNCTION finance.validate_intent_lines() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 line jsonb;dr numeric;cr numeric;sum_dr numeric:=0;sum_cr numeric:=0;
 dimension text;expected_account text;expected_amount numeric;seen text[]:=ARRAY[]::text[];
BEGIN
 IF jsonb_typeof(NEW.lines) IS DISTINCT FROM 'array' THEN RAISE EXCEPTION 'intent lines must be an array' USING ERRCODE='23514';END IF;
 IF jsonb_array_length(NEW.lines)<>3 THEN RAISE EXCEPTION 'three native intent lines required' USING ERRCODE='23514';END IF;
 FOR line IN SELECT value FROM jsonb_array_elements(NEW.lines) LOOP
  IF jsonb_typeof(line) IS DISTINCT FROM 'object'
   OR jsonb_typeof(line->'dr') IS DISTINCT FROM 'string'
   OR jsonb_typeof(line->'cr') IS DISTINCT FROM 'string'
   OR jsonb_typeof(line->'account_code') IS DISTINCT FROM 'string'
   OR jsonb_typeof(line->'dimension') IS DISTINCT FROM 'string'
   OR coalesce(line->>'dr','')!~'^[0-9]+[.][0-9]{4}$'
   OR coalesce(line->>'cr','')!~'^[0-9]+[.][0-9]{4}$' THEN
   RAISE EXCEPTION 'complete finite exact line fields required' USING ERRCODE='23514';
  END IF;
  dr:=(line->>'dr')::numeric;cr:=(line->>'cr')::numeric;dimension:=line->>'dimension';
  IF dimension=ANY(seen) THEN RAISE EXCEPTION 'intent dimensions must be unique' USING ERRCODE='23514';END IF;
  CASE dimension
   WHEN 'patient_ar' THEN expected_account:=NEW.mapping_snapshot->>'patient_ar_account';expected_amount:=abs(NEW.patient_amount);
   WHEN 'payer_ar' THEN expected_account:=NEW.mapping_snapshot->>'payer_ar_account';expected_amount:=abs(NEW.payer_amount);
   WHEN 'unbilled_revenue' THEN expected_account:=NEW.mapping_snapshot->>'unbilled_revenue_account';expected_amount:=abs(NEW.net_amount);
   ELSE RAISE EXCEPTION 'unknown native intent dimension' USING ERRCODE='23514';
  END CASE;
  IF expected_account IS NULL OR expected_account='' OR (line->>'account_code') IS DISTINCT FROM expected_account THEN RAISE EXCEPTION 'line account differs from frozen mapping' USING ERRCODE='23514';END IF;
  IF (NEW.source_type='charge' AND dimension IN ('patient_ar','payer_ar')) OR (NEW.source_type='reversal' AND dimension='unbilled_revenue') THEN
   IF dr IS DISTINCT FROM expected_amount OR cr IS DISTINCT FROM 0::numeric THEN RAISE EXCEPTION 'native debit allocation mismatch' USING ERRCODE='23514';END IF;
  ELSE
   IF cr IS DISTINCT FROM expected_amount OR dr IS DISTINCT FROM 0::numeric THEN RAISE EXCEPTION 'native credit allocation mismatch' USING ERRCODE='23514';END IF;
  END IF;
  seen:=array_append(seen,dimension);sum_dr:=sum_dr+dr;sum_cr:=sum_cr+cr;
 END LOOP;
 IF sum_dr IS DISTINCT FROM NEW.total_dr OR sum_cr IS DISTINCT FROM NEW.total_cr OR sum_dr IS DISTINCT FROM sum_cr THEN RAISE EXCEPTION 'intent lines do not balance' USING ERRCODE='23514';END IF;
 RETURN NEW;
END;$$;
GRANT EXECUTE ON FUNCTION finance.validate_intent_lines() TO aluraya_runtime;
