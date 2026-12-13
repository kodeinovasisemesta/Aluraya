-- Lab and radiology get separate permissions; nurses may triage IGD patients via
-- a final care assessment note; pharmacists get formulary/stock review.
ALTER TABLE care.notes ADD COLUMN triage jsonb CHECK (triage IS NULL OR jsonb_typeof(triage) = 'object');

UPDATE iam.roles SET permissions = '["scope.read","files.read","files.write","master.read","catalog.read","governance.read","quality.report","lab.read","lab.write","lab.review","supply.read"]'::jsonb, updated_at = now() WHERE code = 'laboratorium';
UPDATE iam.roles SET permissions = '["scope.read","files.read","files.write","master.read","catalog.read","governance.read","quality.report","radiology.read","radiology.write","radiology.review"]'::jsonb, updated_at = now() WHERE code = 'radiologi';
UPDATE iam.roles SET permissions = permissions || '["episodes.triage"]'::jsonb,
  description = 'Triase IGD, asuhan keperawatan/kebidanan, catatan, handover dan pemberian obat (eMAR).', updated_at = now()
  WHERE code = 'perawat' AND NOT (permissions @> '["episodes.triage"]'::jsonb);
UPDATE iam.roles SET permissions = permissions || '["pharmacy.review","supply.review","revenue.quote"]'::jsonb,
  description = 'Telaah resep, penyiapan, verifikasi dan serah obat, formularium, stok depo farmasi dan konfirmasi eMAR.', updated_at = now()
  WHERE code = 'apoteker' AND NOT (permissions @> '["pharmacy.review"]'::jsonb);
UPDATE iam.roles SET permissions = permissions || '["lab.read","radiology.read"]'::jsonb, updated_at = now()
  WHERE code = 'manajemen' AND NOT (permissions @> '["lab.read"]'::jsonb);
