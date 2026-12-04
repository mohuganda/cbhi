-- Phase 5: records store the organisation unit that owns them (Task 41). Groups get theirs in #44.
ALTER TABLE member ADD COLUMN IF NOT EXISTS organisation_unit_id bigint REFERENCES organisation_unit_hierrachy(id);
ALTER TABLE policy_member ADD COLUMN IF NOT EXISTS organisation_unit_id bigint REFERENCES organisation_unit_hierrachy(id);
ALTER TABLE service_encounter ADD COLUMN IF NOT EXISTS organisation_unit_id bigint REFERENCES organisation_unit_hierrachy(id);
ALTER TABLE service_utilization ADD COLUMN IF NOT EXISTS organisation_unit_id bigint REFERENCES organisation_unit_hierrachy(id);

-- Enrolments belong to their scheme's unit.
UPDATE policy_member enrolment SET organisation_unit_id = scheme.organisation_unit_id
FROM policy JOIN scheme ON scheme.id = policy.scheme_id
WHERE policy.id = enrolment.policy_id AND enrolment.organisation_unit_id IS NULL;

-- Members belong to the unit they were registered at (the creator's), else their latest enrolment's.
UPDATE member SET organisation_unit_id = COALESCE(
    (SELECT membership.organisation_unit_id FROM "user" creator
     JOIN user_organization membership ON membership.user_id = creator.id AND membership.status = 'ACTIVE'
     WHERE creator.username = member.created_by ORDER BY membership.is_primary DESC, membership.id LIMIT 1),
    (SELECT enrolment.organisation_unit_id FROM policy_member enrolment
     WHERE enrolment.member_id = member.id AND enrolment.is_current
     ORDER BY enrolment.effective_date DESC, enrolment.id DESC LIMIT 1))
WHERE organisation_unit_id IS NULL;

-- Encounters belong to the provider facility; utilisation to its encounter.
UPDATE service_encounter encounter SET organisation_unit_id = provider.organisation_unit_id
FROM provider WHERE provider.id = encounter.provider_id AND encounter.organisation_unit_id IS NULL;
UPDATE service_utilization utilization SET organisation_unit_id = encounter.organisation_unit_id
FROM service_encounter encounter WHERE encounter.id = utilization.encounter_id AND utilization.organisation_unit_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_member_organisation_unit_id ON member (organisation_unit_id);
CREATE INDEX IF NOT EXISTS idx_policy_member_organisation_unit_id ON policy_member (organisation_unit_id);
CREATE INDEX IF NOT EXISTS idx_service_encounter_organisation_unit_id ON service_encounter (organisation_unit_id);
CREATE INDEX IF NOT EXISTS idx_service_utilization_organisation_unit_id ON service_utilization (organisation_unit_id);
