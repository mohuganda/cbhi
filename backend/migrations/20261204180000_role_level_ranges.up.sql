-- Each role may be newly assigned only at organisation unit levels inside its
-- range (1 national, 2 region, 3 district, 4 local government, 5 subcounty or
-- division, 6 facility, 7 clinic). Existing assignments are not changed.
ALTER TABLE role ADD COLUMN IF NOT EXISTS min_level integer NOT NULL DEFAULT 1;
ALTER TABLE role ADD COLUMN IF NOT EXISTS max_level integer NOT NULL DEFAULT 7;

UPDATE role SET min_level = ranges.min_level, max_level = ranges.max_level
FROM (VALUES
    ('IMIS_ADMINISTRATOR', 1, 1),
    ('SCHEME_ADMINISTRATOR', 1, 6),
    ('MANAGER', 1, 6),
    ('ACCOUNTANT', 1, 6),
    ('CLAIM_ADMINISTRATOR', 1, 6),
    ('OFFLINE_ADMINISTRATOR', 1, 6),
    ('HF_ADMINISTRATOR', 5, 7),
    ('ENROLMENT_OFFICER', 3, 7),
    ('CLERK', 3, 7),
    ('RECEPTIONIST', 6, 7),
    ('MEDICAL_OFFICER', 6, 7),
    ('CLAIM_CONTRIBUTOR', 6, 7)
) AS ranges(role_code, min_level, max_level)
WHERE role.role_code = ranges.role_code;

ALTER TABLE role DROP CONSTRAINT IF EXISTS role_level_range;
ALTER TABLE role ADD CONSTRAINT role_level_range CHECK (min_level BETWEEN 1 AND 7 AND max_level BETWEEN min_level AND 7);
