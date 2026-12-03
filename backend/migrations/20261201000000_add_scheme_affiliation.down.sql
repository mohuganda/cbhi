DROP INDEX IF EXISTS idx_scheme_affiliation;
ALTER TABLE scheme DROP CONSTRAINT IF EXISTS chk_scheme_affiliation;
ALTER TABLE scheme DROP COLUMN IF EXISTS affiliation;
