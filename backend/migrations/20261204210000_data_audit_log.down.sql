DO $$
DECLARE
    audited text;
BEGIN
    FOREACH audited IN ARRAY ARRAY['member', 'policy_member', 'premium_invoice', 'premium_payment', 'service_encounter',
        'service_utilization', 'group', 'group_member', 'user', 'scheme', 'policy', 'organization', 'role']
    LOOP
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', audited || '_data_audit_update', audited);
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', audited || '_data_audit', audited);
    END LOOP;
END $$;
DROP FUNCTION IF EXISTS record_data_change();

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

-- Keeps recorded entries; only the column added here goes.
DROP INDEX IF EXISTS access_audit_log_record_idx;
DROP INDEX IF EXISTS access_audit_log_unit_idx;
ALTER TABLE access_audit_log DROP COLUMN IF EXISTS organisation_unit_id;
