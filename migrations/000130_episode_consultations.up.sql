-- F3 Konsultasi, rawat bersama dan alih DPJP pada episode IGD/rawat inap.
-- kind: consult (sekali jawab), co_care (rawat bersama), transfer (alih DPJP).
-- Status: requested -> answered (consult) | accepted (co_care, transfer) |
-- declined | cancelled; co_care accepted -> ended. Isi permintaan tidak berubah;
-- hanya status, jawaban dan penutupan yang diisi sekali sesuai alurnya.
CREATE TABLE frontdesk.episode_consultations(
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 episode_id uuid NOT NULL,
 kind text NOT NULL CHECK(kind IN('consult','co_care','transfer')),
 requested_by uuid NOT NULL REFERENCES iam.users(id),
 from_staff_id uuid NOT NULL,
 from_snapshot jsonb NOT NULL CHECK(jsonb_typeof(from_snapshot)='object'),
 to_staff_id uuid NOT NULL,
 to_user_id uuid NOT NULL REFERENCES iam.users(id),
 to_snapshot jsonb NOT NULL CHECK(jsonb_typeof(to_snapshot)='object'),
 question text NOT NULL CHECK(length(btrim(question)) BETWEEN 10 AND 2000),
 status text NOT NULL CHECK(status IN('requested','answered','accepted','declined','cancelled','ended')),
 answer text NOT NULL DEFAULT '' CHECK(length(answer)<=4000),
 responded_by uuid REFERENCES iam.users(id),
 responded_at timestamptz,
 closed_by uuid REFERENCES iam.users(id),
 closed_at timestamptz,
 close_reason text NOT NULL DEFAULT '' CHECK(length(close_reason)<=1000),
 version bigint NOT NULL CHECK(version>0),
 requested_at timestamptz NOT NULL,
 UNIQUE(id,facility_id),
 FOREIGN KEY(episode_id,facility_id) REFERENCES frontdesk.encounters(id,facility_id),
 CHECK(from_staff_id<>to_staff_id),
 CHECK(status<>'answered' OR kind='consult' AND length(btrim(answer))>=10),
 CHECK(status<>'accepted' OR kind IN('co_care','transfer')),
 CHECK(status<>'ended' OR kind='co_care'),
 CHECK((status IN('answered','accepted','declined','ended'))=(responded_at IS NOT NULL AND responded_by IS NOT NULL)),
 CHECK((status IN('cancelled','ended'))=(closed_at IS NOT NULL AND closed_by IS NOT NULL AND length(btrim(close_reason))>=10))
);
CREATE INDEX episode_consultations_episode ON frontdesk.episode_consultations(facility_id,episode_id,requested_at DESC);
CREATE INDEX episode_consultations_target ON frontdesk.episode_consultations(facility_id,to_user_id,status);
-- Satu permintaan terbuka per jenis dan dokter tujuan.
CREATE UNIQUE INDEX episode_consultations_open ON frontdesk.episode_consultations(facility_id,episode_id,kind,to_staff_id) WHERE status IN('requested','accepted');

CREATE FUNCTION frontdesk.protect_episode_consultation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 moving text[] := ARRAY['status','version','answer','responded_by','responded_at','closed_by','closed_at','close_reason'];
BEGIN
 IF NEW.version<>OLD.version+1 OR (to_jsonb(NEW)-moving)<>(to_jsonb(OLD)-moving)
  OR NOT((OLD.status='requested' AND NEW.status IN('answered','accepted','declined','cancelled'))
      OR (OLD.status='accepted' AND OLD.kind='co_care' AND NEW.status='ended')) THEN
  RAISE EXCEPTION 'Episode consultation transition not allowed' USING ERRCODE='23514';
 END IF;
 IF OLD.responded_at IS NOT NULL AND (NEW.responded_at,NEW.responded_by,NEW.answer) IS DISTINCT FROM (OLD.responded_at,OLD.responded_by,OLD.answer) THEN
  RAISE EXCEPTION 'Episode consultation response is written once' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER episode_consultation_guard BEFORE UPDATE ON frontdesk.episode_consultations FOR EACH ROW EXECUTE FUNCTION frontdesk.protect_episode_consultation();

GRANT SELECT,INSERT,UPDATE ON frontdesk.episode_consultations TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON frontdesk.episode_consultations FROM aluraya_runtime;
