-- Add scoped Finance roles; existing users and permissions remain unchanged.
ALTER TABLE iam.users DROP CONSTRAINT users_role_check;
ALTER TABLE iam.users ADD CONSTRAINT users_role_check
    CHECK (role IN ('admin', 'clinician', 'viewer', 'billing_viewer', 'billing_return_maker', 'billing_return_reviewer', 'billing_cashier', 'billing_shift_reviewer', 'billing_invoice_officer', 'billing_invoice_void_reviewer', 'finance_viewer', 'finance_maker', 'finance_reviewer'));
