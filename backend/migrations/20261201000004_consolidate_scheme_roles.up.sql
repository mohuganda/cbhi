-- Keep one active assignment per user. An active administrator assignment
-- takes precedence, followed by the primary assignment within that role.
CREATE TEMP TABLE scheme_role_replacements ON COMMIT DROP AS
WITH ranked AS (
    SELECT assignment.*,
           CASE
               WHEN role.role_code ~* 'administrator|administror'
                 OR role.role_name ~* 'administrator|administror'
               THEN 'SCHEME_ADMINISTRATOR'
               ELSE 'SCHEME_USER'
           END AS target_code
    FROM user_role assignment
    JOIN role ON role.id = assignment.role_id
    WHERE role.is_current = TRUE
      AND assignment.effective_start_date <= CURRENT_TIMESTAMP
      AND (assignment.effective_end_date IS NULL OR assignment.effective_end_date > CURRENT_TIMESTAMP)
)
SELECT DISTINCT ON (user_id) user_id, organization_id, effective_end_date, target_code
FROM ranked
ORDER BY user_id, target_code, is_primary DESC, effective_start_date DESC, id DESC;

UPDATE user_role assignment
SET effective_end_date = GREATEST(assignment.effective_start_date, CURRENT_TIMESTAMP)
WHERE (assignment.effective_end_date IS NULL OR assignment.effective_end_date > CURRENT_TIMESTAMP)
  AND (
      assignment.user_id IN (SELECT user_id FROM scheme_role_replacements)
      OR assignment.role_id IN (
          SELECT id FROM role
          WHERE is_current IS NOT TRUE AND role_code IN ('SCHEME_ADMINISTRATOR', 'SCHEME_USER')
      )
  );

INSERT INTO role (role_code, role_name, is_current, created_by)
VALUES ('SCHEME_ADMINISTRATOR', 'Scheme Administrator', TRUE, 'migration'),
       ('SCHEME_USER', 'Scheme User', TRUE, 'migration')
ON CONFLICT (role_code) DO UPDATE
SET role_name = EXCLUDED.role_name, is_current = TRUE;

INSERT INTO user_role (user_id, role_id, organization_id, effective_start_date,
                       effective_end_date, is_primary, assigned_at, assigned_by)
SELECT selected.user_id, role.id, selected.organization_id, CURRENT_TIMESTAMP,
       selected.effective_end_date, TRUE, CURRENT_TIMESTAMP, 'migration'
FROM scheme_role_replacements selected
JOIN role ON role.role_code = selected.target_code;

UPDATE role
SET is_current = FALSE
WHERE is_current = TRUE
  AND role_code NOT IN ('SCHEME_ADMINISTRATOR', 'SCHEME_USER');
