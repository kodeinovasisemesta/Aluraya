-- Dokumen pendukung episode IGD/rawat inap (G7): surat rujukan, hasil penunjang
-- dari luar, berkas penjamin, persetujuan. Berkas disimpan dan dipindai oleh
-- modul berkas privat; tabel ini hanya menautkan berkas yang sudah bersih ke
-- satu episode. Satu berkas hanya untuk satu episode. Tautan tidak dihapus,
-- hanya ditarik dengan alasan.

CREATE TABLE frontdesk.episode_documents(
 id uuid PRIMARY KEY,
 facility_id uuid NOT NULL,
 episode_id uuid NOT NULL,
 file_id uuid NOT NULL UNIQUE REFERENCES private_files.files(id),
 kind text NOT NULL CHECK(kind IN('referral','external_result','coverage','consent','identity','other')),
 title text NOT NULL CHECK(length(btrim(title)) BETWEEN 3 AND 120),
 note text NOT NULL DEFAULT '' CHECK(length(note)<=500),
 status text NOT NULL CHECK(status IN('active','withdrawn')),
 attached_by uuid NOT NULL REFERENCES iam.users(id),
 attached_at timestamptz NOT NULL,
 withdrawn_by uuid REFERENCES iam.users(id),
 withdrawn_at timestamptz,
 withdraw_reason text NOT NULL DEFAULT '',
 UNIQUE(id,facility_id),
 FOREIGN KEY(episode_id,facility_id) REFERENCES frontdesk.episodes(id,facility_id),
 CHECK((status='withdrawn')=(withdrawn_by IS NOT NULL AND withdrawn_at IS NOT NULL AND length(btrim(withdraw_reason))>=10))
);
CREATE INDEX episode_documents_episode ON frontdesk.episode_documents(facility_id,episode_id,attached_at DESC,id);

-- Tautan aktif hanya boleh ditarik sekali; isi lainnya tetap.
CREATE FUNCTION frontdesk.protect_episode_document() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 withdraw_cols text[] := ARRAY['status','withdrawn_by','withdrawn_at','withdraw_reason'];
BEGIN
 IF OLD.status<>'active' OR NEW.status<>'withdrawn' OR (to_jsonb(NEW)-withdraw_cols)<>(to_jsonb(OLD)-withdraw_cols) THEN
  RAISE EXCEPTION 'Episode document immutable except withdrawal' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER episode_document_guard BEFORE UPDATE ON frontdesk.episode_documents FOR EACH ROW EXECUTE FUNCTION frontdesk.protect_episode_document();

GRANT SELECT,INSERT,UPDATE ON frontdesk.episode_documents TO aluraya_runtime;
REVOKE DELETE,TRUNCATE ON frontdesk.episode_documents FROM aluraya_runtime;
