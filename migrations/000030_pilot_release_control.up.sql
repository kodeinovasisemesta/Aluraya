CREATE TABLE governance.pilot_releases(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,lineage_id uuid NOT NULL,parent_id uuid,
 code text NOT NULL,name text NOT NULL,unit_id uuid NOT NULL,
 purpose text NOT NULL CHECK(purpose IN('engineering_rehearsal','operational_pilot')),
 target_environment text NOT NULL CHECK(target_environment IN('development','staging','production')),
 starts_at timestamptz NOT NULL,ends_at timestamptz NOT NULL CHECK(ends_at>starts_at),
 capabilities jsonb NOT NULL CHECK(jsonb_typeof(capabilities)='array' AND jsonb_array_length(capabilities) BETWEEN 1 AND 30),
 sop_document_ids jsonb NOT NULL CHECK(jsonb_typeof(sop_document_ids)='array' AND jsonb_array_length(sop_document_ids)<=30),support_contact text NOT NULL,rollback_plan text NOT NULL,
 scope_hash text NOT NULL CHECK(scope_hash ~ '^[a-f0-9]{64}$'),status text NOT NULL CHECK(status IN('draft','submitted','closed')),
 revision bigint NOT NULL CHECK(revision>0),version bigint NOT NULL CHECK(version>0),
 created_by uuid NOT NULL REFERENCES iam.users(id),last_edited_by uuid NOT NULL REFERENCES iam.users(id),submitted_by uuid REFERENCES iam.users(id),
 created_at timestamptz NOT NULL,updated_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),UNIQUE(facility_id,code,revision),UNIQUE(lineage_id,revision),
 FOREIGN KEY(parent_id,facility_id)REFERENCES governance.pilot_releases(id,facility_id),
 CHECK(purpose<>'engineering_rehearsal' OR target_environment<>'production')
);
CREATE INDEX pilot_release_scope ON governance.pilot_releases(facility_id,created_at DESC,id);
CREATE TABLE governance.pilot_evidence(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,release_id uuid NOT NULL,gate_code text NOT NULL,
 origin text NOT NULL CHECK(origin IN('engineering','rs_attestation','partner_attestation')),
 reference text NOT NULL,content_sha256 text NOT NULL CHECK(content_sha256 ~ '^[a-f0-9]{64}$'),summary text NOT NULL,
 observed_at timestamptz NOT NULL,expires_at timestamptz NOT NULL CHECK(expires_at>observed_at),scope_hash text NOT NULL CHECK(scope_hash ~ '^[a-f0-9]{64}$'),
 created_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,
 UNIQUE(id,facility_id,release_id),FOREIGN KEY(release_id,facility_id)REFERENCES governance.pilot_releases(id,facility_id)
);
CREATE TABLE governance.pilot_evidence_reviews(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,release_id uuid NOT NULL,evidence_id uuid NOT NULL,
 outcome text NOT NULL CHECK(outcome IN('accepted','rejected')),reviewed_by uuid NOT NULL REFERENCES iam.users(id),reason text NOT NULL,evidence_ref text NOT NULL,created_at timestamptz NOT NULL,
 UNIQUE(evidence_id),FOREIGN KEY(evidence_id,facility_id,release_id)REFERENCES governance.pilot_evidence(id,facility_id,release_id)
);
CREATE TABLE governance.pilot_issues(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,release_id uuid NOT NULL,title text NOT NULL,
 severity text NOT NULL CHECK(severity IN('blocker','high','medium','low')),risk_class text NOT NULL CHECK(risk_class IN('patient_identity','record_privacy','stock_money','core_availability','general')),
 description text NOT NULL,reported_by uuid NOT NULL REFERENCES iam.users(id),created_at timestamptz NOT NULL,
 UNIQUE(id,facility_id,release_id),FOREIGN KEY(release_id,facility_id)REFERENCES governance.pilot_releases(id,facility_id)
);
CREATE TABLE governance.pilot_issue_resolutions(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,release_id uuid NOT NULL,issue_id uuid NOT NULL,resolved_by uuid NOT NULL REFERENCES iam.users(id),reason text NOT NULL,evidence_ref text NOT NULL,created_at timestamptz NOT NULL,
 UNIQUE(issue_id),FOREIGN KEY(issue_id,facility_id,release_id)REFERENCES governance.pilot_issues(id,facility_id,release_id)
);
CREATE TABLE governance.pilot_decisions(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,release_id uuid NOT NULL,
 outcome text NOT NULL CHECK(outcome IN('go','no_go')),acknowledgement text NOT NULL CHECK(acknowledgement IN('engineering_rehearsal_only','rs_operational_authorization_recorded','no_go_review_only')),
 snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot)='object'),snapshot_hash text NOT NULL CHECK(snapshot_hash ~ '^[a-f0-9]{64}$'),created_by uuid NOT NULL REFERENCES iam.users(id),reason text NOT NULL,evidence_ref text NOT NULL,created_at timestamptz NOT NULL,
 UNIQUE(release_id),FOREIGN KEY(release_id,facility_id)REFERENCES governance.pilot_releases(id,facility_id)
);
CREATE TABLE governance.pilot_history(
 id uuid PRIMARY KEY,facility_id uuid NOT NULL,release_id uuid NOT NULL,action text NOT NULL,version bigint NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),reason text NOT NULL,evidence_ref text NOT NULL,created_at timestamptz NOT NULL,
 UNIQUE(release_id,version),FOREIGN KEY(release_id,facility_id)REFERENCES governance.pilot_releases(id,facility_id)
);
CREATE TABLE governance.pilot_requests(
 facility_id uuid NOT NULL,actor_id uuid NOT NULL REFERENCES iam.users(id),idempotency_key uuid NOT NULL,action text NOT NULL,payload_hash text NOT NULL CHECK(payload_hash ~ '^[a-f0-9]{64}$'),response jsonb NOT NULL,created_at timestamptz NOT NULL,
 PRIMARY KEY(facility_id,actor_id,idempotency_key)
);
CREATE FUNCTION governance.protect_pilot_release()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN
 IF OLD.status='closed' OR NEW.id<>OLD.id OR NEW.facility_id<>OLD.facility_id OR NEW.lineage_id<>OLD.lineage_id OR NEW.parent_id IS DISTINCT FROM OLD.parent_id OR NEW.code<>OLD.code OR NEW.revision<>OLD.revision OR NEW.created_by<>OLD.created_by OR NEW.created_at<>OLD.created_at OR NEW.version<>OLD.version+1 THEN RAISE EXCEPTION 'pilot release identity/version/terminal immutable' USING ERRCODE='23514';END IF;
 IF OLD.status<>'draft' AND (to_jsonb(NEW)-ARRAY['status','version','updated_at']) IS DISTINCT FROM (to_jsonb(OLD)-ARRAY['status','version','updated_at']) THEN RAISE EXCEPTION 'submitted pilot scope immutable' USING ERRCODE='23514';END IF;
 IF NOT((OLD.status='draft' AND NEW.status IN('draft','submitted')) OR(OLD.status='submitted' AND NEW.status IN('submitted','closed'))) THEN RAISE EXCEPTION 'pilot lifecycle invalid' USING ERRCODE='23514';END IF;
 IF NEW.status='submitted' AND NEW.submitted_by IS NULL THEN RAISE EXCEPTION 'pilot submitter required' USING ERRCODE='23514';END IF;
 IF NEW.status='closed' AND NOT EXISTS(SELECT 1 FROM governance.pilot_decisions d WHERE d.release_id=NEW.id AND d.facility_id=NEW.facility_id) THEN RAISE EXCEPTION 'pilot decision required' USING ERRCODE='23514';END IF;
 RETURN NEW;END;$$;
CREATE TRIGGER pilot_release_guard BEFORE UPDATE ON governance.pilot_releases FOR EACH ROW EXECUTE FUNCTION governance.protect_pilot_release();
CREATE FUNCTION governance.validate_pilot_child()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE release governance.pilot_releases%ROWTYPE;creator uuid;
BEGIN
 SELECT * INTO release FROM governance.pilot_releases WHERE id=NEW.release_id AND facility_id=NEW.facility_id;
 IF NOT FOUND OR release.status='closed' THEN RAISE EXCEPTION 'pilot source unavailable/closed' USING ERRCODE='23514';END IF;
 IF TG_TABLE_NAME='pilot_evidence_reviews' THEN
  SELECT created_by INTO creator FROM governance.pilot_evidence WHERE id=NEW.evidence_id;
  IF creator=NEW.reviewed_by THEN RAISE EXCEPTION 'pilot evidence independent review required' USING ERRCODE='23514';END IF;
 ELSIF TG_TABLE_NAME='pilot_issue_resolutions' THEN
  SELECT reported_by INTO creator FROM governance.pilot_issues WHERE id=NEW.issue_id;
  IF creator=NEW.resolved_by THEN RAISE EXCEPTION 'pilot issue independent resolution required' USING ERRCODE='23514';END IF;
 ELSIF TG_TABLE_NAME='pilot_decisions' THEN
  IF release.status<>'submitted' OR NEW.created_by IN(release.created_by,release.last_edited_by,release.submitted_by) THEN RAISE EXCEPTION 'pilot decision independent reviewer required' USING ERRCODE='23514';END IF;
  IF (NEW.outcome='no_go' AND NEW.acknowledgement<>'no_go_review_only') OR (NEW.outcome='go' AND ((release.purpose='engineering_rehearsal' AND NEW.acknowledgement<>'engineering_rehearsal_only') OR (release.purpose='operational_pilot' AND NEW.acknowledgement<>'rs_operational_authorization_recorded'))) THEN RAISE EXCEPTION 'pilot acknowledgement mismatch' USING ERRCODE='23514';END IF;
  IF NEW.snapshot->'item'->>'id' IS DISTINCT FROM release.id::text OR NEW.snapshot->'item'->>'facility_id' IS DISTINCT FROM release.facility_id::text OR NEW.snapshot->'item'->>'scope_hash' IS DISTINCT FROM release.scope_hash OR NEW.snapshot->'item'->>'version' IS DISTINCT FROM release.version::text OR (NEW.outcome='go' AND NEW.snapshot->'readiness'->>'ready' IS DISTINCT FROM 'true') THEN RAISE EXCEPTION 'pilot decision snapshot source/readiness mismatch' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;END;$$;
CREATE TRIGGER pilot_evidence_source_guard BEFORE INSERT ON governance.pilot_evidence FOR EACH ROW EXECUTE FUNCTION governance.validate_pilot_child();
CREATE TRIGGER pilot_review_guard BEFORE INSERT ON governance.pilot_evidence_reviews FOR EACH ROW EXECUTE FUNCTION governance.validate_pilot_child();
CREATE TRIGGER pilot_issue_source_guard BEFORE INSERT ON governance.pilot_issues FOR EACH ROW EXECUTE FUNCTION governance.validate_pilot_child();
CREATE TRIGGER pilot_resolution_guard BEFORE INSERT ON governance.pilot_issue_resolutions FOR EACH ROW EXECUTE FUNCTION governance.validate_pilot_child();
CREATE TRIGGER pilot_decision_guard BEFORE INSERT ON governance.pilot_decisions FOR EACH ROW EXECUTE FUNCTION governance.validate_pilot_child();
GRANT SELECT,INSERT,UPDATE ON governance.pilot_releases TO aluraya_runtime;
GRANT SELECT,INSERT ON governance.pilot_evidence,governance.pilot_evidence_reviews,governance.pilot_issues,governance.pilot_issue_resolutions,governance.pilot_decisions,governance.pilot_history,governance.pilot_requests TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON governance.pilot_releases FROM aluraya_runtime;
REVOKE UPDATE,DELETE,TRUNCATE ON governance.pilot_evidence,governance.pilot_evidence_reviews,governance.pilot_issues,governance.pilot_issue_resolutions,governance.pilot_decisions,governance.pilot_history,governance.pilot_requests FROM aluraya_runtime;
GRANT EXECUTE ON FUNCTION governance.protect_pilot_release(),governance.validate_pilot_child()TO aluraya_runtime;
