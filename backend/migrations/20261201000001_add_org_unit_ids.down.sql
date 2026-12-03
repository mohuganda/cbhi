-- Restore only rows that still have the values written by the migration.
UPDATE provider p
SET organisation_unit_id = NULL,
    updated_at = backup.updated_at,
    updated_by = backup.updated_by
FROM migration_20261201000001_provider_backup backup
WHERE p.id = backup.id
  AND p.organisation_unit_id = backup.organisation_unit_id
  AND p.updated_at = backup.applied_at
  AND p.updated_by = 'SYSTEM';

UPDATE scheme s
SET organisation_unit_id = NULL,
    updated_at = backup.updated_at
FROM migration_20261201000001_scheme_backup backup
WHERE s.id = backup.id
  AND s.organisation_unit_id = backup.organisation_unit_id
  AND s.updated_at = backup.applied_at;

DROP TABLE migration_20261201000001_provider_backup;
DROP TABLE migration_20261201000001_scheme_backup;
