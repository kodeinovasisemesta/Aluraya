-- Re-screening during a stay: an observation note may carry one screening done
-- with a published Governance instrument. The server stores the computed score;
-- care.protect_row() already keeps the whole row immutable once final.
ALTER TABLE care.notes
  ADD COLUMN screening jsonb,
  ADD CONSTRAINT care_note_screening_object CHECK (
    screening IS NULL OR (
      kind = 'observation' AND assessment IS NULL AND triage IS NULL
      AND jsonb_typeof(screening) = 'object'
      AND jsonb_typeof(screening -> 'result') = 'object'
    )
  );
