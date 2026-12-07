DROP INDEX IF EXISTS idx_organization_organisation_unit_id;
ALTER TABLE organization DROP COLUMN IF EXISTS organisation_unit_id;
