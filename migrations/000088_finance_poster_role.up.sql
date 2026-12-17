-- A separate system role executes approved journals and reversals. No account
-- is enrolled automatically, and no general-purpose role gains these grants.
INSERT INTO iam.roles (code, name, description, base_role, system, sort_order)
VALUES ('finance_poster', 'Keuangan — pembukuan',
        'Membukukan jurnal dan melaksanakan pembalikan yang telah disetujui.',
        'finance_poster', true, 73);
