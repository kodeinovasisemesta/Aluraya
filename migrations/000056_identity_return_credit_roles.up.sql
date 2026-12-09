-- Add return-credit maker/reviewer roles; preserve all existing users.
ALTER TABLE iam.users DROP CONSTRAINT users_role_check;
ALTER TABLE iam.users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'clinician', 'viewer', 'billing_viewer', 'billing_return_maker', 'billing_return_reviewer'));
