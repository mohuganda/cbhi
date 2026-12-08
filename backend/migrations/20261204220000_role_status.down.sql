-- Restored roles and assignments are left as they are.
ALTER TABLE role DROP CONSTRAINT IF EXISTS chk_role_status;
ALTER TABLE role DROP COLUMN IF EXISTS status;
