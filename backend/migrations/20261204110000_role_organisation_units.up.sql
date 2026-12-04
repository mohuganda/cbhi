-- Phase 4: each role assignment carries the organisation unit it applies to (Tasks 37 and 39).
ALTER TABLE user_role ADD COLUMN IF NOT EXISTS organisation_unit_id bigint REFERENCES organisation_unit_hierrachy(id);

-- Existing assignments apply at the user's primary active unit.
UPDATE user_role assignment SET organisation_unit_id = unit.organisation_unit_id
FROM (
    SELECT DISTINCT ON (user_id) user_id, organisation_unit_id FROM user_organization
    WHERE status = 'ACTIVE' AND (effective_to IS NULL OR effective_to >= CURRENT_DATE)
    ORDER BY user_id, is_primary DESC, id
) unit
WHERE unit.user_id = assignment.user_id AND assignment.organisation_unit_id IS NULL;

-- IMIS Administrators are national: their role applies at the level-1 unit.
UPDATE user_role assignment SET organisation_unit_id = national.id
FROM role, (SELECT id FROM organisation_unit_hierrachy WHERE hierarchy_level = 1 AND is_current ORDER BY id LIMIT 1) national
WHERE role.id = assignment.role_id AND role.role_code = 'IMIS_ADMINISTRATOR';

-- Keep today's access: other active units of the user get the same roles.
INSERT INTO user_role (user_id, role_id, organisation_unit_id, effective_start_date, effective_end_date, is_primary, assigned_by)
SELECT assignment.user_id, assignment.role_id, membership.organisation_unit_id, assignment.effective_start_date,
       assignment.effective_end_date, FALSE, 'rbac-org-units'
FROM user_role assignment
JOIN role ON role.id = assignment.role_id AND role.role_code <> 'IMIS_ADMINISTRATOR'
JOIN user_organization membership ON membership.user_id = assignment.user_id AND membership.status = 'ACTIVE'
    AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)
    AND membership.organisation_unit_id <> assignment.organisation_unit_id
WHERE NOT EXISTS (
    SELECT 1 FROM user_role existing
    WHERE existing.user_id = assignment.user_id AND existing.role_id = assignment.role_id
      AND existing.organisation_unit_id = membership.organisation_unit_id
);

CREATE UNIQUE INDEX IF NOT EXISTS user_role_user_role_unit_start_key
    ON user_role (user_id, role_id, organisation_unit_id, effective_start_date);
CREATE INDEX IF NOT EXISTS idx_user_role_organisation_unit_id ON user_role (organisation_unit_id);
