INSERT INTO iam.roles (code,name,description,base_role,system,sort_order) VALUES
 ('ipsrs_technician','IPSRS — teknisi','Mencatat aset operasional, kerusakan, pekerjaan dan bukti pengujian alat.','ipsrs_technician',true,82),
 ('ipsrs_reviewer','IPSRS — pemeriksa','Memeriksa bukti, menolak atau menyetujui kelayakan alat secara independen.','ipsrs_reviewer',true,83);

ALTER TABLE frontdesk.schedules ADD COLUMN equipment_id uuid,
 ADD FOREIGN KEY(equipment_id,facility_id) REFERENCES supply.equipment(id,facility_id);
CREATE INDEX frontdesk_equipment_slots ON frontdesk.schedules(facility_id,equipment_id,starts_at,ends_at)
 WHERE status='published' AND equipment_id IS NOT NULL;

CREATE OR REPLACE FUNCTION diagnostics.frontdesk_equipment_conflict(
 fac uuid,equipment uuid,at_start timestamptz,at_end timestamptz)
 RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
 SELECT EXISTS(SELECT FROM frontdesk.schedules s WHERE s.facility_id=fac AND s.equipment_id=equipment
   AND s.status='published' AND s.starts_at<at_end AND s.ends_at>at_start)
$$;

CREATE FUNCTION frontdesk.equipment_schedulable(fac uuid,equip uuid,at_start timestamptz,at_end timestamptz,own uuid)
 RETURNS boolean LANGUAGE sql STABLE SET search_path=pg_catalog,pg_temp AS $$
 SELECT equip IS NULL OR (supply.equipment_available(fac,equip,at_start,at_end) IS TRUE
   AND NOT EXISTS(SELECT FROM frontdesk.schedules s WHERE s.facility_id=fac AND s.equipment_id=equip
     AND s.status='published' AND s.id IS DISTINCT FROM own AND s.starts_at<at_end AND s.ends_at>at_start)
   AND NOT EXISTS(SELECT FROM diagnostics.equipment_bookings b WHERE b.facility_id=fac AND b.equipment_id=equip
     AND b.starts_at<at_end AND b.ends_at>at_start))
$$;
REVOKE ALL ON FUNCTION frontdesk.equipment_schedulable(uuid,uuid,timestamptz,timestamptz,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION frontdesk.equipment_schedulable(uuid,uuid,timestamptz,timestamptz,uuid) TO aluraya_runtime;

CREATE VIEW frontdesk.schedule_info AS
 SELECT s.*,e.code AS equipment_code,e.name AS equipment_name,e.location_code AS equipment_location,
   NOT frontdesk.equipment_schedulable(s.facility_id,s.equipment_id,s.starts_at,s.ends_at,s.id) AS equipment_blocked
 FROM frontdesk.schedules s LEFT JOIN supply.equipment_register e ON e.facility_id=s.facility_id AND e.id=s.equipment_id;
GRANT SELECT ON frontdesk.schedule_info TO aluraya_runtime;

CREATE FUNCTION frontdesk.check_schedule_equipment() RETURNS trigger LANGUAGE plpgsql
 SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF TG_OP='UPDATE' AND OLD.status<>'draft' AND OLD.equipment_id IS NOT NULL AND NEW.equipment_id IS NULL THEN
   RAISE EXCEPTION 'replacement device required' USING ERRCODE='23514';
 END IF;
 IF NEW.equipment_id IS NOT NULL AND NEW.status IN ('draft','published') THEN
   IF current_setting('transaction_isolation')<>'read committed' THEN
     RAISE EXCEPTION 'current equipment status required' USING ERRCODE='23514';
   END IF;
   PERFORM pg_advisory_xact_lock(hashtextextended('supply:'||NEW.facility_id::text,0));
   IF NOT frontdesk.equipment_schedulable(NEW.facility_id,NEW.equipment_id,NEW.starts_at,NEW.ends_at,NEW.id) THEN
     RAISE EXCEPTION 'unavailable equipment' USING ERRCODE='23514';
   END IF;
 END IF;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION frontdesk.check_schedule_equipment() FROM PUBLIC;
CREATE TRIGGER frontdesk_equipment_guard BEFORE INSERT OR UPDATE ON frontdesk.schedules
 FOR EACH ROW EXECUTE FUNCTION frontdesk.check_schedule_equipment();
