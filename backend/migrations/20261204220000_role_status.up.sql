-- Roles are kept and switched on or off with status instead of being retired.
-- An INACTIVE role grants nothing and can't be newly assigned; its assignments
-- are kept, so making it ACTIVE again restores them.
ALTER TABLE role ADD COLUMN IF NOT EXISTS status varchar(10) NOT NULL DEFAULT 'ACTIVE';
DO $$ BEGIN
    ALTER TABLE role ADD CONSTRAINT chk_role_status CHECK (status IN ('ACTIVE', 'INACTIVE'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

-- 20261201000004 (#82) retired every role except SCHEME_ADMINISTRATOR and
-- SCHEME_USER and replaced each user's assignments with one of those two.
-- Undo that: bring the standard roles back and restore the assignments.
UPDATE role SET is_current = TRUE
WHERE is_current = FALSE AND role_code IN (
    'ENROLMENT_OFFICER', 'MANAGER', 'ACCOUNTANT', 'CLERK', 'MEDICAL_OFFICER', 'SCHEME_ADMINISTRATOR',
    'IMIS_ADMINISTRATOR', 'RECEPTIONIST', 'CLAIM_ADMINISTRATOR', 'CLAIM_CONTRIBUTOR', 'HF_ADMINISTRATOR',
    'OFFLINE_ADMINISTRATOR');

-- That migration ran in one transaction, so its replacements share one timestamp:
-- assignments it ended have that end date, and the ones it added start then.
CREATE TEMP TABLE consolidation ON COMMIT DROP AS
SELECT DISTINCT assignment.assigned_at AS ran_at
FROM user_role assignment JOIN role ON role.id = assignment.role_id
WHERE assignment.assigned_by = 'migration' AND assignment.effective_start_date = assignment.assigned_at
  AND role.role_code IN ('SCHEME_ADMINISTRATOR', 'SCHEME_USER');

UPDATE user_role SET effective_end_date = NULL
WHERE effective_end_date IN (SELECT ran_at FROM consolidation)
  AND NOT (assigned_by = 'migration' AND assigned_at IN (SELECT ran_at FROM consolidation));

UPDATE user_role SET effective_end_date = CURRENT_TIMESTAMP
WHERE assigned_by = 'migration' AND assigned_at IN (SELECT ran_at FROM consolidation)
  AND (effective_end_date IS NULL OR effective_end_date > CURRENT_TIMESTAMP)
  AND role_id IN (SELECT id FROM role WHERE role_code IN ('SCHEME_ADMINISTRATOR', 'SCHEME_USER'));

-- SCHEME_USER grants no privileges yet; it stays off until it is given some.
UPDATE role SET status = 'INACTIVE' WHERE role_code = 'SCHEME_USER'
  AND NOT EXISTS (SELECT 1 FROM role_privilege WHERE role_privilege.role_id = role.id);
