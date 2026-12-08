-- SCHEME_USER (from #82) is day-to-day scheme work: members, enrolment, groups,
-- encounters and claims. It deletes nothing and handles no payments, users,
-- roles, scheme set-up, reports or claim approval. Databases that skipped
-- #82's migration don't have the role yet, so it is created here if missing.
INSERT INTO role (role_code, role_name, description, min_level, max_level, is_current, created_by)
VALUES ('SCHEME_USER', 'Scheme User', 'Day-to-day scheme work: members, enrolment, groups, encounters and claims.', 1, 7, TRUE, 'migration')
ON CONFLICT (role_code) DO UPDATE SET is_current = TRUE,
    description = COALESCE(role.description, EXCLUDED.description);

INSERT INTO role_privilege (role_id, privilege_id, effective_start_date, created_by)
SELECT role.id, privilege.id, CURRENT_TIMESTAMP, 'migration'
FROM role JOIN privilege ON privilege.privilege_code IN (
    'MEMBER_SEARCH', 'MEMBER_VIEW', 'MEMBER_CREATE', 'MEMBER_UPDATE', 'ELIGIBILITY_CHECK',
    'POLICY_VIEW', 'POLICY_MEMBER_ADD', 'POLICY_UPDATE',
    'GROUP_VIEW', 'GROUP_CREATE', 'GROUP_UPDATE', 'GROUP_MEMBER_ADD', 'GROUP_MEMBER_REMOVE',
    'CLAIM_VIEW', 'CLAIM_CREATE', 'CLAIM_ITEM_CREATE', 'CLAIM_ITEM_UPDATE', 'CLAIM_SUBMIT',
    'PRODUCT_VIEW', 'SCHEME_VIEW', 'SERVICE_VIEW', 'PROVIDER_VIEW',
    'DASHBOARD_VIEW', 'DOCUMENT_VIEW', 'DOCUMENT_UPLOAD')
WHERE role.role_code = 'SCHEME_USER'
  AND NOT EXISTS (SELECT 1 FROM role_privilege existing WHERE existing.role_id = role.id AND existing.privilege_id = privilege.id
      AND existing.effective_start_date <= CURRENT_TIMESTAMP
      AND (existing.effective_end_date IS NULL OR existing.effective_end_date > CURRENT_TIMESTAMP));

UPDATE role SET status = 'ACTIVE' WHERE role_code = 'SCHEME_USER';
