-- One immutable operational identity per approved opening. No monetary
-- fields are copied into the equipment register or its audit history.
CREATE TABLE supply.equipment (
 id uuid PRIMARY KEY, facility_id uuid NOT NULL, UNIQUE(id,facility_id),
 asset_id uuid NOT NULL UNIQUE,
 FOREIGN KEY(asset_id,facility_id) REFERENCES finance.fixed_asset_documents(id,facility_id),
 code text NOT NULL, name text NOT NULL,
 serial_number text NOT NULL CHECK(length(btrim(serial_number)) BETWEEN 1 AND 100 AND serial_number !~ '[[:cntrl:]]'),
 modality text NOT NULL DEFAULT '' CHECK(modality='' OR modality ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$'),
 created_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX equipment_serial ON supply.equipment(facility_id,lower(btrim(serial_number)));
CREATE INDEX equipment_modality ON supply.equipment(facility_id,modality);

CREATE VIEW supply.equipment_candidates AS
 SELECT a.facility_id,a.id AS asset_id,a.code,a.name,coalesce(p.serial_number,'') AS serial_number,
        coalesce(p.po_number,'') AS po_number,coalesce(p.receipt_number,'') AS receipt_number
 FROM finance.fixed_asset_documents a
 LEFT JOIN supply.procurement_receipts p ON p.facility_id=a.facility_id AND p.receipt_id=a.receipt_id
 WHERE a.kind='asset_opening' AND a.status='approved'
   AND (a.receipt_id IS NULL OR (p.kind='asset' AND p.serial_number<>''))
   AND NOT EXISTS (SELECT FROM supply.equipment e WHERE e.asset_id=a.id);

-- Each command appends a snapshot under the inventory lock. The current
-- version is also the last event, so changing deadlines, technician or
-- custody cannot overwrite a previous decision or supporting evidence.
CREATE TABLE supply.equipment_events (
 equipment_id uuid NOT NULL, facility_id uuid NOT NULL, version bigint NOT NULL CHECK(version>0),
 PRIMARY KEY(equipment_id,version),
 FOREIGN KEY(equipment_id,facility_id) REFERENCES supply.equipment(id,facility_id),
 action text NOT NULL CHECK(action IN ('register','reassign','damage','plan','reschedule','start','complete','review')),
 actor_id uuid NOT NULL REFERENCES iam.users(id), created_at timestamptz NOT NULL,
 reason text NOT NULL CHECK(length(btrim(reason)) BETWEEN 10 AND 200),
 evidence_ref text NOT NULL CHECK(length(btrim(evidence_ref)) BETWEEN 10 AND 200),
 asset_id uuid, serial_number text, modality text,
 location_id uuid NOT NULL, FOREIGN KEY(location_id,facility_id) REFERENCES supply.locations(id,facility_id),
 location_code text NOT NULL, responsible text NOT NULL CHECK(length(btrim(responsible)) BETWEEN 2 AND 120),
 maintenance_due date NOT NULL CHECK(isfinite(maintenance_due)),
 calibration_due date NOT NULL CHECK(isfinite(calibration_due)),
 status text NOT NULL CHECK(status IN ('available','damaged','planned','working','review')),
 ticket_number text CHECK(ticket_number ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$'),
 work_number text CHECK(work_number ~ '^[A-Z0-9][A-Z0-9._/-]{0,63}$'),
 work_kind text CHECK(work_kind IN ('maintenance','calibration','repair')),
 technician text CHECK(length(btrim(technician)) BETWEEN 2 AND 120),
 starts_at timestamptz, ends_at timestamptz,
 started_at timestamptz, completed_at timestamptz,
 passed boolean, approved boolean, next_due date CHECK(isfinite(next_due)),
 CHECK((action='register')=(asset_id IS NOT NULL)),
 CHECK((action='complete')=(passed IS NOT NULL)),
 CHECK((action='review')=(approved IS NOT NULL)),
 CHECK(num_nonnulls(work_number,work_kind,technician,starts_at,ends_at) IN (0,5)
   AND isfinite(starts_at) AND isfinite(ends_at) AND starts_at<ends_at)
);
CREATE UNIQUE INDEX equipment_ticket ON supply.equipment_events(facility_id,ticket_number) WHERE action='damage';
CREATE UNIQUE INDEX equipment_work ON supply.equipment_events(facility_id,work_number) WHERE action='plan';

CREATE INDEX equipment_work_actors ON supply.equipment_events(equipment_id,work_number,actor_id)
 WHERE work_number IS NOT NULL;

-- The original planner and every person rescheduling, starting or testing
-- the job remain ineligible to review it, even after several reschedules.
-- Registration has no job number and is reviewed against its submitter.
CREATE FUNCTION supply.equipment_independent(device uuid,job text,submitter uuid,reviewer uuid)
RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
 SELECT reviewer IS NOT NULL AND submitter IS NOT NULL AND reviewer<>submitter
   AND NOT EXISTS (SELECT FROM supply.equipment_events
     WHERE equipment_id=device AND work_number=job AND actor_id=reviewer)
$$;
REVOKE ALL ON FUNCTION supply.equipment_independent(uuid,text,uuid,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION supply.equipment_independent(uuid,text,uuid,uuid) TO aluraya_runtime;

CREATE FUNCTION supply.advance_equipment() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
DECLARE
 prior supply.equipment_events%ROWTYPE;
 card supply.equipment_candidates%ROWTYPE;
 today date;
BEGIN
 IF current_setting('transaction_isolation')<>'read committed' THEN
   RAISE EXCEPTION 'current equipment state required' USING ERRCODE='23514';
 END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
 NEW.created_at:=clock_timestamp();
 today:=(NEW.created_at AT TIME ZONE 'Asia/Jakarta')::date;
 IF NEW.action='register' THEN
   SELECT * INTO card FROM supply.equipment_candidates
     WHERE facility_id=NEW.facility_id AND asset_id=NEW.asset_id;
   IF NOT FOUND OR NEW.version<>1 OR (card.serial_number<>'' AND NEW.serial_number IS DISTINCT FROM card.serial_number)
      OR NEW.maintenance_due<=today OR NEW.calibration_due<=today THEN
     RAISE EXCEPTION 'invalid asset registration' USING ERRCODE='23514',CONSTRAINT='equipment_registration';
   END IF;
   INSERT INTO supply.equipment(id,facility_id,asset_id,code,name,serial_number,modality,created_at)
   VALUES (NEW.equipment_id,NEW.facility_id,card.asset_id,card.code,card.name,NEW.serial_number,coalesce(NEW.modality,''),NEW.created_at);
   NEW.status:='review';
 ELSE
   SELECT * INTO prior FROM supply.equipment_events
     WHERE equipment_id=NEW.equipment_id AND facility_id=NEW.facility_id ORDER BY version DESC LIMIT 1;
   IF NOT FOUND OR NEW.version<>prior.version+1 THEN
     RAISE EXCEPTION 'stale equipment revision' USING ERRCODE='23514',CONSTRAINT='equipment_revision';
   END IF;
   NEW.maintenance_due:=prior.maintenance_due;
   NEW.calibration_due:=prior.calibration_due;
   IF NEW.action<>'reassign' THEN
     NEW.location_id:=prior.location_id;
     NEW.responsible:=prior.responsible;
   END IF;
 END IF;
 IF NEW.action IN ('register','reassign') THEN
   SELECT l.code INTO NEW.location_code FROM supply.locations l JOIN master.organization_nodes w
     ON w.facility_id=l.facility_id AND w.id=l.warehouse_id
     WHERE l.facility_id=NEW.facility_id AND l.id=NEW.location_id AND l.active AND w.active FOR SHARE OF l,w;
   IF NOT FOUND THEN
     RAISE EXCEPTION 'inactive equipment location' USING ERRCODE='23514',CONSTRAINT='equipment_location';
   END IF;
 ELSE
   NEW.location_code:=prior.location_code;
 END IF;
 -- Only the initiating event supplies mutable fields. Subsequent decisions
 -- inherit the immutable ticket and order, even after an unsuccessful test.
 IF NEW.action<>'damage' THEN NEW.ticket_number:=prior.ticket_number; END IF;
 IF NEW.action<>'plan' THEN
   NEW.work_number:=prior.work_number;
   NEW.work_kind:=prior.work_kind;
   IF NEW.action<>'reschedule' THEN
     NEW.technician:=prior.technician;
     NEW.starts_at:=prior.starts_at;
     NEW.ends_at:=prior.ends_at;
   END IF;
 END IF;
 IF NEW.action<>'plan' THEN
   NEW.started_at:=prior.started_at;
   NEW.completed_at:=prior.completed_at;
 END IF;
 IF NEW.action<>'complete' THEN NEW.next_due:=NULL; END IF;
 CASE NEW.action
   WHEN 'register' THEN NULL;
   WHEN 'reassign' THEN
     IF prior.status NOT IN ('available','damaged') OR
         (NEW.location_id,NEW.responsible) IS NOT DISTINCT FROM (prior.location_id,prior.responsible) THEN
       RAISE EXCEPTION 'cannot reassign' USING ERRCODE='23514',CONSTRAINT='equipment_transition';
     END IF;
     NEW.status:=prior.status;
   WHEN 'damage' THEN
     IF NEW.ticket_number IS NULL THEN RAISE EXCEPTION 'ticket required' USING ERRCODE='23514'; END IF;
     NEW.status:='damaged';
   WHEN 'plan','reschedule' THEN
     IF (NEW.action='plan' AND (prior.status NOT IN ('available','damaged')
          OR (prior.status='damaged')<>(NEW.work_kind='repair')))
       OR (NEW.action='reschedule' AND prior.status<>'planned')
       OR NEW.work_number IS NULL OR NEW.ends_at<=NEW.created_at
       OR (NEW.starts_at AT TIME ZONE 'Asia/Jakarta')::date<today THEN
       RAISE EXCEPTION 'cannot plan work' USING ERRCODE='23514',CONSTRAINT='equipment_transition';
     END IF;
     NEW.status:='planned';
   WHEN 'start' THEN
     IF prior.status<>'planned' OR NEW.created_at<prior.starts_at THEN
       RAISE EXCEPTION 'cannot start work' USING ERRCODE='23514',CONSTRAINT='equipment_transition';
     END IF;
     NEW.status:='working';
     NEW.started_at:=NEW.created_at;
   WHEN 'complete' THEN
     IF prior.status<>'working' OR (NEW.passed AND prior.work_kind<>'repair')<>(NEW.next_due IS NOT NULL)
       OR NEW.next_due<=today THEN
       RAISE EXCEPTION 'invalid test' USING ERRCODE='23514',CONSTRAINT='equipment_transition';
     END IF;
     NEW.completed_at:=NEW.created_at;
     NEW.status:=CASE WHEN NEW.passed THEN 'review' ELSE 'damaged' END;
   WHEN 'review' THEN
     IF prior.status<>'review' OR NOT supply.equipment_independent(
        NEW.equipment_id,prior.work_number,prior.actor_id,NEW.actor_id) THEN
       RAISE EXCEPTION 'independent review required' USING ERRCODE='23514',CONSTRAINT='equipment_transition';
     END IF;
     NEW.status:=CASE WHEN NEW.approved THEN 'available' ELSE 'damaged' END;
     IF NEW.approved THEN
       IF prior.work_kind='maintenance' THEN NEW.maintenance_due:=prior.next_due; END IF;
       IF prior.work_kind='calibration' THEN NEW.calibration_due:=prior.next_due; END IF;
     END IF;
   ELSE RAISE EXCEPTION 'unknown action' USING ERRCODE='23514';
 END CASE;
 -- Completed or invalidated work remains in history, never in the next job.
 IF NEW.action IN ('reassign','damage') OR (NEW.action='review' AND NEW.approved) THEN
   IF NEW.status='available' THEN NEW.ticket_number:=NULL; END IF;
   NEW.work_number:=NULL; NEW.work_kind:=NULL; NEW.technician:=NULL;
   NEW.starts_at:=NULL; NEW.ends_at:=NULL;
   NEW.started_at:=NULL; NEW.completed_at:=NULL;
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION supply.advance_equipment() FROM PUBLIC;
CREATE TRIGGER equipment_guard BEFORE INSERT ON supply.equipment_events
 FOR EACH ROW EXECUTE FUNCTION supply.advance_equipment();

CREATE VIEW supply.equipment_register AS
 SELECT e.*,x.version,x.location_id,l.code AS location_code,x.responsible,
    x.maintenance_due,x.calibration_due,x.ticket_number,x.work_number,x.work_kind,x.technician,
    x.starts_at,x.ends_at,x.started_at,x.completed_at,x.next_due,x.reason,x.evidence_ref,
    x.actor_id AS updated_by,x.created_at AS updated_at,
    (least(x.maintenance_due,x.calibration_due)<=clock.today+30) AS due_soon,
    CASE WHEN x.status='available' AND least(x.maintenance_due,x.calibration_due)<=clock.today THEN 'overdue'
         ELSE x.status END AS status,
    coalesce(l.active AND w.active AND (b.id IS NULL OR (b.status='released' AND (b.expires_on IS NULL OR b.expires_on>clock.today)))
      AND least(x.maintenance_due,x.calibration_due)>clock.today
      AND (x.status='available' OR (x.status='planned' AND x.work_kind<>'repair' AND clock.live<x.starts_at)),false) AS available,
    b.expires_on
 FROM supply.equipment e
 CROSS JOIN LATERAL (SELECT * FROM supply.equipment_events h WHERE h.equipment_id=e.id
    ORDER BY version DESC LIMIT 1) x
 JOIN supply.locations l ON l.facility_id=e.facility_id AND l.id=x.location_id
 JOIN master.organization_nodes w ON w.facility_id=l.facility_id AND w.id=l.warehouse_id
 JOIN finance.fixed_asset_documents d ON d.facility_id=e.facility_id AND d.id=e.asset_id
 LEFT JOIN supply.purchase_receipts r ON r.facility_id=d.facility_id AND r.id=d.receipt_id
 LEFT JOIN supply.batches b ON b.facility_id=r.facility_id AND b.id=r.batch_id
 CROSS JOIN (SELECT statement_timestamp() AS live,(statement_timestamp() AT TIME ZONE 'Asia/Jakarta')::date AS today) clock;

-- Exclusive interval end. After planned work starts, time alone never
-- restores fitness. Only independent review of a passed test can do so.
CREATE FUNCTION supply.equipment_available(fac uuid,equipment uuid,at_start timestamptz,at_end timestamptz)
RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
 SELECT EXISTS (SELECT FROM supply.equipment_register r
   WHERE r.facility_id=fac AND r.id=equipment AND r.available
     AND isfinite(at_start) AND isfinite(at_end) AND at_start<at_end
     AND at_end<=least(r.maintenance_due,r.calibration_due,r.expires_on)::timestamp AT TIME ZONE 'Asia/Jakarta'
     AND (r.status='available' OR (r.status='planned' AND at_end<=r.starts_at)))
$$;
REVOKE ALL ON FUNCTION supply.equipment_available(uuid,uuid,timestamptz,timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION supply.equipment_available(uuid,uuid,timestamptz,timestamptz) TO aluraya_runtime;

REVOKE ALL ON supply.equipment,supply.equipment_candidates,supply.equipment_events,supply.equipment_register FROM PUBLIC,aluraya_runtime;
GRANT SELECT ON supply.equipment,supply.equipment_candidates,supply.equipment_events,supply.equipment_register TO aluraya_runtime;
GRANT INSERT(equipment_id,facility_id,version,action,actor_id,reason,evidence_ref,
 asset_id,serial_number,modality,location_id,responsible,maintenance_due,calibration_due,
 ticket_number,work_number,work_kind,technician,starts_at,ends_at,passed,approved,next_due)
 ON supply.equipment_events TO aluraya_runtime;
