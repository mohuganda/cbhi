-- Waiving a premium needs its own privilege (Task 60), held by Scheme Administrators.
INSERT INTO privilege (privilege_code, privilege_name, description, status, created_by)
VALUES ('PREMIUM_WAIVE', 'Waive Premium', 'Enrol a member with the premium waived, giving a reason.', 'ACTIVE', 'rbac-waive')
ON CONFLICT (privilege_code) DO NOTHING;

INSERT INTO role_privilege (role_id, privilege_id, effective_start_date, created_by)
SELECT role.id, privilege.id, CURRENT_TIMESTAMP, 'rbac-waive'
FROM role JOIN privilege ON privilege.privilege_code = 'PREMIUM_WAIVE'
WHERE role.role_code = 'SCHEME_ADMINISTRATOR'
  AND NOT EXISTS (
    SELECT 1 FROM role_privilege existing
    WHERE existing.role_id = role.id AND existing.privilege_id = privilege.id
      AND (existing.effective_end_date IS NULL OR existing.effective_end_date > CURRENT_TIMESTAMP));
