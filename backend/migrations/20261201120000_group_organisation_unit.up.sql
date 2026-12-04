-- Groups belong to the organisation unit of the user who created them and are
-- visible through the organisation hierarchy, like members and reports.
ALTER TABLE "group"
    ADD COLUMN IF NOT EXISTS organisation_unit_id bigint REFERENCES organisation_unit_hierrachy(id);

-- Backfill from the creator's primary unit, preferring a current, active
-- assignment and otherwise the most recent one. Groups whose creator cannot be
-- found (for example a removed account) fall back to the national root unit so
-- national users can still see and reassign them instead of losing them.
UPDATE "group" g
SET organisation_unit_id = COALESCE(
    (SELECT membership.organisation_unit_id
     FROM "user" creator
     JOIN user_organization membership ON membership.user_id = creator.id
     WHERE creator.username = g.created_by
     ORDER BY (membership.status = 'ACTIVE'
               AND membership.effective_from <= CURRENT_DATE
               AND (membership.effective_to IS NULL OR membership.effective_to >= CURRENT_DATE)) DESC,
              membership.is_primary DESC, membership.effective_from DESC, membership.id DESC
     LIMIT 1),
    (SELECT unit.id FROM organisation_unit_hierrachy unit
     WHERE unit.parent_id IS NULL
     ORDER BY unit.hierarchy_level, unit.id
     LIMIT 1))
WHERE g.organisation_unit_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_group_organisation_unit_id ON "group" (organisation_unit_id);
