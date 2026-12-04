DROP INDEX IF EXISTS idx_group_organisation_unit_id;
ALTER TABLE "group" DROP COLUMN IF EXISTS organisation_unit_id;
