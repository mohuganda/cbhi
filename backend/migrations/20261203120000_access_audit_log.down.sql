-- Rolling back deletes the recorded audit history; back up the table first.
DROP TRIGGER IF EXISTS role_privilege_audit_update ON role_privilege;
DROP TRIGGER IF EXISTS role_privilege_audit ON role_privilege;
DROP TRIGGER IF EXISTS user_organization_audit_update ON user_organization;
DROP TRIGGER IF EXISTS user_organization_audit ON user_organization;
DROP TRIGGER IF EXISTS user_role_audit_update ON user_role;
DROP TRIGGER IF EXISTS user_role_audit ON user_role;
DROP FUNCTION IF EXISTS record_access_change();
DROP TABLE IF EXISTS access_audit_log;
DROP FUNCTION IF EXISTS access_audit_log_append_only();
