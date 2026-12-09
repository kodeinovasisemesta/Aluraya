ALTER TABLE care.notes
  ADD COLUMN assessment jsonb,
  ADD CONSTRAINT care_note_assessment_object CHECK (
    assessment IS NULL OR (kind = 'assessment' AND jsonb_typeof(assessment) = 'object')
  );
