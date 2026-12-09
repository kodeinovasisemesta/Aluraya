-- Fail closed for any pre-existing review/clarification without the complete
-- owner safety fingerprint; fresh clinical actions require a new assessment.
ALTER TABLE pharmacy.rx_reviews ADD COLUMN safety_hash text NOT NULL DEFAULT '' CHECK(safety_hash='' OR safety_hash ~ '^[a-f0-9]{64}$');
ALTER TABLE pharmacy.rx_clarifications ADD COLUMN safety_hash text NOT NULL DEFAULT '' CHECK(safety_hash='' OR safety_hash ~ '^[a-f0-9]{64}$');
