-- Phase 2 RBAC: privileges for routes that had none, and the role grants agreed in docs/RBAC-PRIVILEGES.md (D1-D5).
INSERT INTO privilege (privilege_code, privilege_name, description, status, created_by)
VALUES
    ('ADMIN_COST_MANAGE', 'Manage Administrative Costs', 'Record and delete administrative costs.', 'ACTIVE', 'rbac-phase2'),
    ('CLAIM_DELETE', 'Delete Claim', 'Delete an encounter and its claim.', 'ACTIVE', 'rbac-phase2'),
    ('GROUP_DELETE', 'Delete Group', 'Delete a group.', 'ACTIVE', 'rbac-phase2'),
    ('GROUP_TYPE_MANAGE', 'Manage Group Types', 'Create and delete group types.', 'ACTIVE', 'rbac-phase2')
ON CONFLICT (privilege_code) DO NOTHING;

INSERT INTO role_privilege (role_id, privilege_id, effective_start_date, created_by)
SELECT role.id, privilege.id, CURRENT_TIMESTAMP, 'rbac-phase2'
FROM (VALUES
    -- D1: Scheme Administrator keeps today's administration duties.
    ('SCHEME_ADMINISTRATOR', 'USER_VIEW'), ('SCHEME_ADMINISTRATOR', 'USER_CREATE'), ('SCHEME_ADMINISTRATOR', 'USER_UPDATE'),
    ('SCHEME_ADMINISTRATOR', 'USER_DEACTIVATE'), ('SCHEME_ADMINISTRATOR', 'USER_ROLE_ASSIGN'), ('SCHEME_ADMINISTRATOR', 'ROLE_VIEW'),
    ('SCHEME_ADMINISTRATOR', 'SCHEME_CREATE'), ('SCHEME_ADMINISTRATOR', 'SCHEME_DEACTIVATE'),
    ('SCHEME_ADMINISTRATOR', 'ORGANIZATION_CREATE'), ('SCHEME_ADMINISTRATOR', 'ORGANIZATION_UPDATE'),
    -- D2: IMIS Administrator keeps its seeded system set (SYSTEM_CONFIG_UPDATE is already seeded).
    -- D3: every role sees the dashboard.
    ('ENROLMENT_OFFICER', 'DASHBOARD_VIEW'), ('ACCOUNTANT', 'DASHBOARD_VIEW'), ('CLERK', 'DASHBOARD_VIEW'),
    ('MEDICAL_OFFICER', 'DASHBOARD_VIEW'), ('RECEPTIONIST', 'DASHBOARD_VIEW'), ('CLAIM_ADMINISTRATOR', 'DASHBOARD_VIEW'),
    ('CLAIM_CONTRIBUTOR', 'DASHBOARD_VIEW'), ('HF_ADMINISTRATOR', 'DASHBOARD_VIEW'), ('OFFLINE_ADMINISTRATOR', 'DASHBOARD_VIEW'),
    -- D5: owners for routes nobody could use.
    ('ACCOUNTANT', 'ADMIN_COST_MANAGE'), ('SCHEME_ADMINISTRATOR', 'ADMIN_COST_MANAGE'),
    ('CLAIM_ADMINISTRATOR', 'CLAIM_DELETE'), ('SCHEME_ADMINISTRATOR', 'GROUP_DELETE'),
    ('SCHEME_ADMINISTRATOR', 'GROUP_TYPE_MANAGE'), ('IMIS_ADMINISTRATOR', 'GROUP_TYPE_MANAGE'),
    ('SCHEME_ADMINISTRATOR', 'MEMBER_DEACTIVATE'), ('SCHEME_ADMINISTRATOR', 'SERVICE_UPDATE'), ('SCHEME_ADMINISTRATOR', 'PROVIDER_UPDATE')
) AS grant_row(role_code, privilege_code)
JOIN role ON role.role_code = grant_row.role_code
JOIN privilege ON privilege.privilege_code = grant_row.privilege_code
WHERE NOT EXISTS (
    SELECT 1 FROM role_privilege existing
    WHERE existing.role_id = role.id AND existing.privilege_id = privilege.id
      AND existing.effective_start_date <= CURRENT_TIMESTAMP
      AND (existing.effective_end_date IS NULL OR existing.effective_end_date > CURRENT_TIMESTAMP)
);
