-- Audit trail for access changes: role assignments (user_role), organisation
-- unit assignments (user_organization) and role privileges (role_privilege).
-- Triggers record every insert, update and delete, whatever made it: the API,
-- a seed script or manual SQL.
--
-- The API identifies the acting user by setting, inside the transaction:
--   SELECT set_config('cbhi.actor_user_id', '<id>', true),
--          set_config('cbhi.actor_username', '<username>', true);
-- Without them the database login is recorded as 'db:<role>'.
--
-- Every statement is safe to run again over its own changes.
CREATE TABLE IF NOT EXISTS access_audit_log (
    id bigserial PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    table_name text NOT NULL,
    operation text NOT NULL CHECK (operation IN ('INSERT', 'UPDATE', 'DELETE')),
    record_id bigint,
    -- The user whose access changed (user_role, user_organization), or the
    -- role whose privileges changed (role_privilege).
    subject_user_id bigint,
    subject_role_id bigint,
    actor_user_id bigint,
    actor text NOT NULL,
    before jsonb,
    after jsonb
);
CREATE INDEX IF NOT EXISTS access_audit_log_subject_user_idx ON access_audit_log (subject_user_id, occurred_at);
CREATE INDEX IF NOT EXISTS access_audit_log_subject_role_idx ON access_audit_log (subject_role_id, occurred_at);
CREATE INDEX IF NOT EXISTS access_audit_log_occurred_at_idx ON access_audit_log (occurred_at);

-- The log is append-only: rows can be added but never changed or removed
-- through normal statements.
CREATE OR REPLACE FUNCTION access_audit_log_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'access_audit_log is append-only';
END;
$$;
DROP TRIGGER IF EXISTS access_audit_log_append_only ON access_audit_log;
CREATE TRIGGER access_audit_log_append_only
    BEFORE UPDATE OR DELETE ON access_audit_log
    FOR EACH ROW EXECUTE FUNCTION access_audit_log_append_only();

CREATE OR REPLACE FUNCTION record_access_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    old_row jsonb := CASE WHEN TG_OP IN ('UPDATE', 'DELETE') THEN to_jsonb(OLD) END;
    new_row jsonb := CASE WHEN TG_OP IN ('INSERT', 'UPDATE') THEN to_jsonb(NEW) END;
    current_row jsonb := COALESCE(new_row, old_row);
    actor_id text := NULLIF(current_setting('cbhi.actor_user_id', true), '');
    actor_name text := NULLIF(current_setting('cbhi.actor_username', true), '');
BEGIN
    INSERT INTO access_audit_log (
        table_name, operation, record_id, subject_user_id, subject_role_id,
        actor_user_id, actor, before, after
    ) VALUES (
        TG_TABLE_NAME, TG_OP, (current_row->>'id')::bigint,
        (current_row->>'user_id')::bigint,
        CASE WHEN TG_TABLE_NAME = 'role_privilege' THEN (current_row->>'role_id')::bigint END,
        actor_id::bigint, COALESCE(actor_name, 'db:' || session_user), old_row, new_row
    );
    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS user_role_audit ON user_role;
CREATE TRIGGER user_role_audit AFTER INSERT OR DELETE ON user_role
    FOR EACH ROW EXECUTE FUNCTION record_access_change();
DROP TRIGGER IF EXISTS user_role_audit_update ON user_role;
CREATE TRIGGER user_role_audit_update AFTER UPDATE ON user_role
    FOR EACH ROW WHEN (OLD.* IS DISTINCT FROM NEW.*) EXECUTE FUNCTION record_access_change();
DROP TRIGGER IF EXISTS user_organization_audit ON user_organization;
CREATE TRIGGER user_organization_audit AFTER INSERT OR DELETE ON user_organization
    FOR EACH ROW EXECUTE FUNCTION record_access_change();
DROP TRIGGER IF EXISTS user_organization_audit_update ON user_organization;
CREATE TRIGGER user_organization_audit_update AFTER UPDATE ON user_organization
    FOR EACH ROW WHEN (OLD.* IS DISTINCT FROM NEW.*) EXECUTE FUNCTION record_access_change();
DROP TRIGGER IF EXISTS role_privilege_audit ON role_privilege;
CREATE TRIGGER role_privilege_audit AFTER INSERT OR DELETE ON role_privilege
    FOR EACH ROW EXECUTE FUNCTION record_access_change();
DROP TRIGGER IF EXISTS role_privilege_audit_update ON role_privilege;
CREATE TRIGGER role_privilege_audit_update AFTER UPDATE ON role_privilege
    FOR EACH ROW WHEN (OLD.* IS DISTINCT FROM NEW.*) EXECUTE FUNCTION record_access_change();
