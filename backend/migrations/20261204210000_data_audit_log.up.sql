-- Extend the append-only audit log from access changes to data changes, and
-- file each entry under the organisation unit of the record it belongs to, so
-- the audit log can be viewed through the hierarchy like everything else.
ALTER TABLE access_audit_log ADD COLUMN IF NOT EXISTS organisation_unit_id bigint;
CREATE INDEX IF NOT EXISTS access_audit_log_unit_idx ON access_audit_log (organisation_unit_id, occurred_at);
CREATE INDEX IF NOT EXISTS access_audit_log_record_idx ON access_audit_log (table_name, record_id);

-- Access changes keep their own function; they now record the unit too.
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
        actor_user_id, actor, before, after, organisation_unit_id
    ) VALUES (
        TG_TABLE_NAME, TG_OP, (current_row->>'id')::bigint,
        (current_row->>'user_id')::bigint,
        CASE WHEN TG_TABLE_NAME = 'role_privilege' THEN (current_row->>'role_id')::bigint END,
        actor_id::bigint, COALESCE(actor_name, 'db:' || session_user), old_row, new_row,
        (current_row->>'organisation_unit_id')::bigint
    );
    RETURN NULL;
END;
$$;

-- Data changes. The actor is the signed-in user when the API set one, else the
-- row's updated_by or created_by (taken from the token since Task 14), else the
-- database login. Password hashes are never stored.
CREATE OR REPLACE FUNCTION record_data_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    old_row jsonb := CASE WHEN TG_OP IN ('UPDATE', 'DELETE') THEN to_jsonb(OLD) - 'password_hash' END;
    new_row jsonb := CASE WHEN TG_OP IN ('INSERT', 'UPDATE') THEN to_jsonb(NEW) - 'password_hash' END;
    current_row jsonb := COALESCE(new_row, old_row);
    actor_name text := COALESCE(NULLIF(current_setting('cbhi.actor_username', true), ''),
        CASE WHEN TG_OP = 'INSERT' THEN NULLIF(current_row->>'created_by', '')
             ELSE COALESCE(NULLIF(current_row->>'updated_by', ''), NULLIF(current_row->>'created_by', '')) END);
    actor_id bigint := NULLIF(current_setting('cbhi.actor_user_id', true), '')::bigint;
    unit_id bigint;
BEGIN
    IF actor_id IS NULL AND actor_name IS NOT NULL THEN
        SELECT id INTO actor_id FROM "user" WHERE username = actor_name AND is_current = TRUE LIMIT 1;
    END IF;
    unit_id := CASE TG_TABLE_NAME
        WHEN 'premium_invoice' THEN (SELECT organisation_unit_id FROM policy_member WHERE id = (current_row->>'principal_policy_member_id')::bigint)
        WHEN 'premium_payment' THEN (SELECT enrolment.organisation_unit_id FROM premium_invoice invoice
            JOIN policy_member enrolment ON enrolment.id = invoice.principal_policy_member_id
            WHERE invoice.id = (current_row->>'premium_invoice_id')::bigint)
        WHEN 'group_member' THEN (SELECT organisation_unit_id FROM "group" WHERE id = (current_row->>'group_id')::bigint)
        WHEN 'policy' THEN (SELECT organisation_unit_id FROM scheme WHERE id = (current_row->>'scheme_id')::bigint)
        ELSE (current_row->>'organisation_unit_id')::bigint
    END;
    INSERT INTO access_audit_log (
        table_name, operation, record_id, subject_user_id, subject_role_id,
        actor_user_id, actor, before, after, organisation_unit_id
    ) VALUES (
        TG_TABLE_NAME, TG_OP, (current_row->>'id')::bigint,
        CASE WHEN TG_TABLE_NAME = 'user' THEN (current_row->>'id')::bigint END,
        CASE WHEN TG_TABLE_NAME = 'role' THEN (current_row->>'id')::bigint END,
        actor_id, COALESCE(actor_name, 'db:' || session_user), old_row, new_row, unit_id
    );
    RETURN NULL;
END;
$$;

DO $$
DECLARE
    audited text;
BEGIN
    FOREACH audited IN ARRAY ARRAY['member', 'policy_member', 'premium_invoice', 'premium_payment', 'service_encounter',
        'service_utilization', 'group', 'group_member', 'user', 'scheme', 'policy', 'organization', 'role']
    LOOP
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', audited || '_data_audit', audited);
        EXECUTE format('CREATE TRIGGER %I AFTER INSERT OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION record_data_change()', audited || '_data_audit', audited);
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', audited || '_data_audit_update', audited);
        EXECUTE format('CREATE TRIGGER %I AFTER UPDATE ON %I FOR EACH ROW WHEN (OLD.* IS DISTINCT FROM NEW.*) EXECUTE FUNCTION record_data_change()', audited || '_data_audit_update', audited);
    END LOOP;
END $$;
