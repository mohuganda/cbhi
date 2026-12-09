-- Append-only audit log of access and data changes. Triggers record every
-- insert, update and delete, whatever made it: the API, a seed script or SQL.
--
-- The API names the acting user inside the transaction:
--   SELECT set_config('cbhi.actor_user_id', '<id>', true),
--          set_config('cbhi.actor_username', '<username>', true);
-- Otherwise the row's assigned_by, updated_by or created_by is used, else the
-- database login as 'db:<role>'.
--
-- Each entry is filed under the organisation unit of the record it belongs to,
-- so the log is viewed through the hierarchy. Every statement is safe to rerun.
CREATE TABLE IF NOT EXISTS access_audit_log (
    id bigserial PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    table_name text NOT NULL,
    operation text NOT NULL CHECK (operation IN ('INSERT', 'UPDATE', 'DELETE')),
    record_id bigint,
    -- The user whose access or account changed, or the role whose privileges changed.
    subject_user_id bigint,
    subject_role_id bigint,
    actor_user_id bigint,
    actor text NOT NULL,
    before jsonb,
    after jsonb,
    organisation_unit_id bigint
);
CREATE INDEX IF NOT EXISTS access_audit_log_subject_user_idx ON access_audit_log (subject_user_id, occurred_at);
CREATE INDEX IF NOT EXISTS access_audit_log_subject_role_idx ON access_audit_log (subject_role_id, occurred_at);
CREATE INDEX IF NOT EXISTS access_audit_log_occurred_at_idx ON access_audit_log (occurred_at);
CREATE INDEX IF NOT EXISTS access_audit_log_unit_idx ON access_audit_log (organisation_unit_id, occurred_at);
CREATE INDEX IF NOT EXISTS access_audit_log_record_idx ON access_audit_log (table_name, record_id);

CREATE OR REPLACE FUNCTION access_audit_log_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'access_audit_log is append-only';
END;
$$;
DROP TRIGGER IF EXISTS access_audit_log_append_only ON access_audit_log;
CREATE TRIGGER access_audit_log_append_only
    BEFORE UPDATE OR DELETE ON access_audit_log
    FOR EACH ROW EXECUTE FUNCTION access_audit_log_append_only();

-- One function for every audited table. Password hashes are never stored.
CREATE OR REPLACE FUNCTION record_audit_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    old_row jsonb := CASE WHEN TG_OP IN ('UPDATE', 'DELETE') THEN to_jsonb(OLD) - 'password_hash' END;
    new_row jsonb := CASE WHEN TG_OP IN ('INSERT', 'UPDATE') THEN to_jsonb(NEW) - 'password_hash' END;
    current_row jsonb := COALESCE(new_row, old_row);
    actor_name text := COALESCE(NULLIF(current_setting('cbhi.actor_username', true), ''),
        NULLIF(current_row->>'assigned_by', ''),
        CASE WHEN TG_OP = 'INSERT' THEN NULLIF(current_row->>'created_by', '')
             ELSE COALESCE(NULLIF(current_row->>'updated_by', ''), NULLIF(current_row->>'created_by', '')) END);
    actor_id bigint := NULLIF(current_setting('cbhi.actor_user_id', true), '')::bigint;
    unit_id bigint := (current_row->>'organisation_unit_id')::bigint;
BEGIN
    IF actor_id IS NULL AND actor_name IS NOT NULL THEN
        SELECT id INTO actor_id FROM "user" WHERE username = actor_name AND is_current = TRUE LIMIT 1;
    END IF;
    -- Records without a unit of their own take it from the scheme or provider they belong to.
    IF unit_id IS NULL THEN
        unit_id := CASE TG_TABLE_NAME
            WHEN 'policy' THEN (SELECT organisation_unit_id FROM scheme WHERE id = (current_row->>'scheme_id')::bigint)
            WHEN 'policy_member' THEN (SELECT scheme.organisation_unit_id FROM policy JOIN scheme ON scheme.id = policy.scheme_id
                WHERE policy.id = (current_row->>'policy_id')::bigint)
            WHEN 'member' THEN (SELECT scheme.organisation_unit_id FROM policy_member enrolment
                JOIN policy ON policy.id = enrolment.policy_id JOIN scheme ON scheme.id = policy.scheme_id
                WHERE enrolment.member_id = (current_row->>'id')::bigint AND enrolment.is_current = TRUE
                ORDER BY enrolment.id DESC LIMIT 1)
            WHEN 'premium_invoice' THEN (SELECT scheme.organisation_unit_id FROM policy JOIN scheme ON scheme.id = policy.scheme_id
                WHERE policy.id = (current_row->>'policy_id')::bigint)
            WHEN 'premium_payment' THEN (SELECT scheme.organisation_unit_id FROM premium_invoice invoice
                JOIN policy ON policy.id = invoice.policy_id JOIN scheme ON scheme.id = policy.scheme_id
                WHERE invoice.id = (current_row->>'premium_invoice_id')::bigint)
            WHEN 'group_member' THEN (SELECT organisation_unit_id FROM "group" WHERE id = (current_row->>'group_id')::bigint)
            WHEN 'service_encounter' THEN (SELECT organisation_unit_id FROM provider WHERE id = (current_row->>'provider_id')::bigint)
            WHEN 'service_utilization' THEN (SELECT provider.organisation_unit_id FROM service_encounter encounter
                JOIN provider ON provider.id = encounter.provider_id WHERE encounter.id = (current_row->>'encounter_id')::bigint)
        END;
    END IF;
    INSERT INTO access_audit_log (
        table_name, operation, record_id, subject_user_id, subject_role_id,
        actor_user_id, actor, before, after, organisation_unit_id
    ) VALUES (
        TG_TABLE_NAME, TG_OP, (current_row->>'id')::bigint,
        CASE WHEN TG_TABLE_NAME = 'user' THEN (current_row->>'id')::bigint ELSE (current_row->>'user_id')::bigint END,
        CASE WHEN TG_TABLE_NAME = 'role' THEN (current_row->>'id')::bigint
             WHEN TG_TABLE_NAME = 'role_privilege' THEN (current_row->>'role_id')::bigint END,
        actor_id, COALESCE(actor_name, 'db:' || session_user), old_row, new_row, unit_id
    );
    RETURN NULL;
END;
$$;

DO $$
DECLARE
    audited text;
BEGIN
    FOREACH audited IN ARRAY ARRAY['user_role', 'user_organization', 'role_privilege', 'member', 'policy_member',
        'premium_invoice', 'premium_payment', 'service_encounter', 'service_utilization', 'group', 'group_member',
        'user', 'scheme', 'policy', 'organization', 'role']
    LOOP
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', audited || '_audit', audited);
        EXECUTE format('CREATE TRIGGER %I AFTER INSERT OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION record_audit_change()', audited || '_audit', audited);
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', audited || '_audit_update', audited);
        EXECUTE format('CREATE TRIGGER %I AFTER UPDATE ON %I FOR EACH ROW WHEN (OLD.* IS DISTINCT FROM NEW.*) EXECUTE FUNCTION record_audit_change()', audited || '_audit_update', audited);
    END LOOP;
END $$;
