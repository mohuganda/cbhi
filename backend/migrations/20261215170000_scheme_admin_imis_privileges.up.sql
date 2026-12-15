-- #82 folded IMIS Administrators into Scheme Administrator, so the Scheme
-- Administrator role also grants every privilege IMIS Administrator grants.
INSERT INTO role_privilege (role_id, privilege_id, effective_start_date, created_by)
SELECT admin.id, imis_grant.privilege_id, CURRENT_TIMESTAMP, 'migration:scheme-admin-imis-privileges'
FROM role admin
JOIN role imis ON imis.role_code = 'IMIS_ADMINISTRATOR'
JOIN role_privilege imis_grant ON imis_grant.role_id = imis.id
    AND imis_grant.effective_start_date <= CURRENT_TIMESTAMP
    AND (imis_grant.effective_end_date IS NULL OR imis_grant.effective_end_date > CURRENT_TIMESTAMP)
WHERE admin.role_code = 'SCHEME_ADMINISTRATOR'
  AND NOT EXISTS (
      SELECT 1 FROM role_privilege held
      WHERE held.role_id = admin.id AND held.privilege_id = imis_grant.privilege_id
        AND held.effective_start_date <= CURRENT_TIMESTAMP
        AND (held.effective_end_date IS NULL OR held.effective_end_date > CURRENT_TIMESTAMP)
  )
GROUP BY admin.id, imis_grant.privilege_id;
