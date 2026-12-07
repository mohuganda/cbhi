-- Organisations (facilities and partners) belong to an organisation unit so
-- they can be listed and deleted through the hierarchy, like groups.
ALTER TABLE organization
    ADD COLUMN IF NOT EXISTS organisation_unit_id bigint REFERENCES organisation_unit_hierrachy(id);

-- A facility's unit comes from its provider (same code). Anything else falls
-- back to the national root so national users can still see and reassign it.
UPDATE organization o
SET organisation_unit_id = COALESCE(
    (SELECT provider.organisation_unit_id FROM provider
     WHERE provider.provider_code = o.code AND provider.organisation_unit_id IS NOT NULL
     ORDER BY provider.is_current DESC, provider.id
     LIMIT 1),
    (SELECT unit.id FROM organisation_unit_hierrachy unit
     WHERE unit.parent_id IS NULL
     ORDER BY unit.hierarchy_level, unit.id
     LIMIT 1))
WHERE o.organisation_unit_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_organization_organisation_unit_id ON organization (organisation_unit_id);
