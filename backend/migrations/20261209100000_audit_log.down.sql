-- Rolling back deletes the recorded audit history; back up the table first.
DO $$
DECLARE
    audited text;
BEGIN
    FOREACH audited IN ARRAY ARRAY['user_role', 'user_organization', 'role_privilege', 'member', 'policy_member',
        'premium_invoice', 'premium_payment', 'service_encounter', 'service_utilization', 'group', 'group_member',
        'user', 'scheme', 'policy', 'organization', 'role']
    LOOP
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', audited || '_audit_update', audited);
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I', audited || '_audit', audited);
    END LOOP;
END $$;
DROP FUNCTION IF EXISTS record_audit_change();
DROP TABLE IF EXISTS access_audit_log;
DROP FUNCTION IF EXISTS access_audit_log_append_only();
