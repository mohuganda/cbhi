LOCK TABLE provider IN SHARE ROW EXCLUSIVE MODE;

-- Remove only providers inserted by this migration.
DELETE FROM provider p
USING migration_20261201000002_inserted_providers inserted
WHERE p.uuid = inserted.uuid;

-- Preserve edits made after the migration.
UPDATE provider p
SET organisation_unit_id = backup.organisation_unit_id,
    updated_at = backup.updated_at,
    updated_by = backup.updated_by
FROM migration_20261201000002_provider_backup backup
WHERE p.uuid = backup.uuid
  AND p.organisation_unit_id IS NOT DISTINCT FROM backup.applied_org_unit_id
  AND p.updated_at IS NOT DISTINCT FROM backup.applied_at
  AND p.updated_by = 'SYSTEM';

DO $$
BEGIN
    IF (SELECT created_by_migration FROM migration_20261201000002_provider_index) THEN
        DROP INDEX uq_provider_provider_code;
    END IF;
END $$;

DROP TABLE migration_20261201000002_provider_backup;
DROP TABLE migration_20261201000002_inserted_providers;
DROP TABLE migration_20261201000002_provider_index;
