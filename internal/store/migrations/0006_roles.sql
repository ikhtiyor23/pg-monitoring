-- Application roles. Existing installs have exactly one user, who is the person
-- who bootstrapped the deployment and must keep full access, so the column
-- defaults to 'admin' rather than to the least-privileged role.

ALTER TABLE app_users
    ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'admin';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'app_users_role_check'
    ) THEN
        ALTER TABLE app_users
            ADD CONSTRAINT app_users_role_check
            CHECK (role IN ('admin', 'operator', 'viewer'));
    END IF;
END $$;
