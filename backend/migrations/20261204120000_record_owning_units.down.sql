ALTER TABLE service_utilization DROP COLUMN IF EXISTS organisation_unit_id;
ALTER TABLE service_encounter DROP COLUMN IF EXISTS organisation_unit_id;
ALTER TABLE policy_member DROP COLUMN IF EXISTS organisation_unit_id;
ALTER TABLE member DROP COLUMN IF EXISTS organisation_unit_id;
