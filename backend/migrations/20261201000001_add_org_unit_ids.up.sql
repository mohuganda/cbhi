-- =====================================================================
-- Migration : Link schemes to organisation units, then sync providers
-- Date      : 2026-12-01
-- Context   : 68 schemes had no organisation_unit_id. Matched by name
--             against the org unit hierarchy (level 6 = facility).
--             61 matched; 7 left NULL (AHMA, NIZW, JOHN, MMAK, RWEN,
--             NDEJ, MURU) - see scheme_orgunit_match_report.csv.
-- Order     : If provider.organisation_unit_id is NOT NULL, run this
--             BEFORE V20261201_2__add_missing_providers.sql. Otherwise it
--             can run after it; step 3 links the new providers.
-- =====================================================================

-- Keep the rollback snapshots consistent with the rows updated below.
LOCK TABLE scheme, provider IN SHARE ROW EXCLUSIVE MODE;

-- 1. Set organisation_unit_id on schemes (only where still empty)
CREATE TABLE migration_20261201000001_scheme_backup AS
SELECT s.id, s.updated_at, v.organisation_unit_id, NOW() AS applied_at
FROM scheme s
JOIN (VALUES
    ('ABED', 2612),
    ('AGON', 2729),
    ('AKIS', 8606),
    ('ALLX', 5452),
    ('ALXX', 2788),
    ('AZUR', 3154),
    ('BETH', 3271),
    ('BISH', 3343),
    ('BUHA', 3540),
    ('BULU', 3672),
    ('BUSH', 3809),
    ('COUX', 4009),
    ('DANI', 4182),
    ('DOUB', 4424),
    ('DRXX', 10689),
    ('EBEN', 4481),
    ('ELIZ', 7594),
    ('FRAA', 8533),
    ('FRAN', 8942),
    ('HOLI', 5156),
    ('HOLY', 5151),
    ('ISLA', 5354),
    ('JJOH', 3316),
    ('JOHK', 10488),
    ('JOSE', 10314),
    ('KABI', 5634),
    ('KACH', 5682),
    ('KANA', 5963),
    ('KARI', 6046),
    ('KDDO', 5561),
    ('KEVI', 10557),
    ('KIBU', 6398),
    ('KIJU', 6522),
    ('KISI', 4040),
    ('KISY', 10590),
    ('KIZB', 10558),
    ('KIZI', 10561),
    ('KLAU', 10566),
    ('KUMI', 6936),
    ('KYEI', 7077),
    ('KYOT', 7125),
    ('MACF', 7922),
    ('MART', 10317),
    ('MARY', 10638),
    ('MIRE', 10455),
    ('MMUK', 8303),
    ('NAMI', 8642),
    ('NAMU', 11315),
    ('NEWL', 8856),
    ('NGOR', 8899),
    ('NNAM', 8717),
    ('NYAK', 9105),
    ('ORUN', 10406),
    ('PADI', 10705),
    ('PAKE', 9433),
    ('PAUL', 10692),
    ('RANC', 4697),
    ('RAPH', 9726),
    ('RUBA', 9854),
    ('RUHA', 9894),
    ('RURA', 9925)
) AS v(scheme_code, organisation_unit_id)
ON s.scheme_code = v.scheme_code
WHERE s.organisation_unit_id IS NULL;

UPDATE scheme s
SET organisation_unit_id = backup.organisation_unit_id,
    updated_at = backup.applied_at
FROM migration_20261201000001_scheme_backup backup
WHERE s.id = backup.id;

-- 2. Safety check: no org unit may be linked to more than one current scheme
DO $$
BEGIN
    IF EXISTS (
        SELECT organisation_unit_id FROM scheme
        WHERE is_current AND organisation_unit_id IS NOT NULL
        GROUP BY organisation_unit_id HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'Duplicate organisation_unit_id across schemes - aborting';
    END IF;
END $$;

-- 3. Copy the org unit to any provider that does not have one yet
CREATE TABLE migration_20261201000001_provider_backup AS
SELECT p.id, p.updated_at, p.updated_by, p.organisation_unit_id,
       p.updated_at AS applied_at
FROM provider p
WHERE p.organisation_unit_id IS NULL
  AND EXISTS (
      SELECT 1 FROM scheme s
      WHERE s.scheme_code = p.provider_code AND s.organisation_unit_id IS NOT NULL
  );

UPDATE provider p
SET    organisation_unit_id = s.organisation_unit_id,
       updated_at           = NOW(),
       updated_by           = 'SYSTEM'
FROM   scheme s
WHERE  p.provider_code = s.scheme_code
  AND  p.organisation_unit_id IS NULL
  AND  s.organisation_unit_id IS NOT NULL;

UPDATE migration_20261201000001_provider_backup backup
SET organisation_unit_id = p.organisation_unit_id,
    applied_at = p.updated_at
FROM provider p
WHERE p.id = backup.id;

-- ---------------------------------------------------------------------
-- Verification
-- ---------------------------------------------------------------------
-- SELECT COUNT(*) FROM scheme WHERE organisation_unit_id IS NULL;   -- expect 7
-- SELECT scheme_code, name FROM scheme WHERE organisation_unit_id IS NULL;
