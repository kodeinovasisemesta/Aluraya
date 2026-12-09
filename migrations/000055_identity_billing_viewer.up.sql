-- Extend the existing user role constraint without modifying user records.
ALTER TABLE iam.users DROP CONSTRAINT users_role_check;
ALTER TABLE iam.users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'clinician', 'viewer', 'billing_viewer'));
