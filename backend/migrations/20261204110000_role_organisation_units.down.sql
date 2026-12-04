DROP INDEX IF EXISTS idx_user_role_organisation_unit_id;
DROP INDEX IF EXISTS user_role_user_role_unit_start_key;
DELETE FROM user_role WHERE assigned_by = 'rbac-org-units';
ALTER TABLE user_role DROP COLUMN IF EXISTS organisation_unit_id;
