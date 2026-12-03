-- =====================================================================
-- Migration : Ensure every current scheme with an organisation unit has a provider
-- Date      : 2026-12-01
-- Replaces  : V20261201_2__add_missing_providers.sql (do not run both)
-- Context   : Backfill providers for schemes with matched organisation units.
--             AHMA, NIZW, JOHN, MMAK, RWEN, MURU and NDEJ are omitted
--             because no organisation unit was matched for them.
-- Assumes   : provider.id has a sequence/identity default;
--             gen_random_uuid() available (PostgreSQL 13+ or pgcrypto).
-- =====================================================================

LOCK TABLE provider IN SHARE ROW EXCLUSIVE MODE;

CREATE TABLE migration_20261201000002_provider_index AS
SELECT to_regclass('uq_provider_provider_code') IS NULL AS created_by_migration;

CREATE TABLE migration_20261201000002_inserted_providers AS
SELECT uuid FROM provider WITH NO DATA;

-- 1. Prevent duplicate provider codes
CREATE UNIQUE INDEX IF NOT EXISTS uq_provider_provider_code
    ON provider (provider_code);

-- 2. Insert the missing providers
WITH inserted AS (
INSERT INTO provider (
    uuid, organisation_unit_id, provider_code, provider_type,
    accreditation_status, accreditation_date, license_number, status,
    created_at, created_by, updated_at, updated_by, is_current
)
SELECT
    gen_random_uuid(), v.organisation_unit_id, v.provider_code, 'HEALTH_FACILITY',
    'ACCREDITED', CURRENT_DATE, NULL, 'ACTIVE',
    NOW(), 'SYSTEM', NOW(), 'SYSTEM', TRUE
FROM (VALUES
    ('ABED', 2612),
    ('BISH', 3343),
    ('BUHA', 3540),
    ('KACH', 5682),
    ('KYEI', 7077),
    ('MIRE', 10455),
    ('NYAK', 9105),
    ('ELIZ', 7594),
    ('FRAN', 8942),
    ('FRAA', 8533),
    ('MARY', 10638),
    ('RANC', 4697),
    ('JOSE', 10314),
    ('KEVI', 10557),
    ('KIZI', 10561),
    ('DANI', 4182),
    ('KIZB', 10558),
    ('NAMU', 11315),
    ('ORUN', 10406),
    ('PADI', 10705),
    ('RUBA', 9854),
    ('BULU', 3672),
    ('KYOT', 7125),
    ('ALXX', 2788),
    ('PAKE', 9433),
    ('KIBU', 6398),
    ('ISLA', 5354),
    ('HOLY', 5151),
    ('HOLI', 5156),
    ('KLAU', 10566),
    ('DRXX', 10689),
    ('MART', 10317),
    ('AGON', 2729),
    ('ALLX', 5452),
    ('AZUR', 3154),
    ('BETH', 3271),
    ('BUSH', 3809),
    ('COUX', 4009),
    ('EBEN', 4481),
    ('KABI', 5634),
    ('KANA', 5963),
    ('KARI', 6046),
    ('KIJU', 6522),
    ('KISI', 4040),
    ('KISY', 10590),
    ('KUMI', 6936),
    ('MACF', 7922),
    ('MMUK', 8303),
    ('NAMI', 8642),
    ('NNAM', 8717),
    ('NEWL', 8856),
    ('NGOR', 8899),
    ('RAPH', 9726),
    ('RUHA', 9894),
    ('RURA', 9925),
    ('JOHK', 10488),
    ('JJOH', 3316),
    ('DOUB', 4424),
    ('PAUL', 10692),
    ('KDDO', 5561),
    ('AKIS', 8606)
) AS v(provider_code, organisation_unit_id)
WHERE EXISTS (
    SELECT 1 FROM scheme s
    WHERE s.scheme_code = v.provider_code
      AND s.is_current
      AND s.organisation_unit_id IS NOT NULL
)
AND NOT EXISTS (SELECT 1 FROM provider p WHERE p.provider_code = v.provider_code)
RETURNING uuid
)
INSERT INTO migration_20261201000002_inserted_providers (uuid)
SELECT uuid FROM inserted;

-- 3. Keep provider org units in line with scheme.
CREATE TABLE migration_20261201000002_provider_backup AS
SELECT p.uuid, p.organisation_unit_id, p.updated_at, p.updated_by,
       p.organisation_unit_id AS applied_org_unit_id, p.updated_at AS applied_at
FROM provider p
WHERE EXISTS (
    SELECT 1 FROM scheme s
    WHERE s.scheme_code = p.provider_code
      AND s.organisation_unit_id IS NOT NULL
      AND p.organisation_unit_id IS DISTINCT FROM s.organisation_unit_id
)
AND NOT EXISTS (
    SELECT 1 FROM migration_20261201000002_inserted_providers inserted
    WHERE inserted.uuid = p.uuid
);

UPDATE provider p
SET    organisation_unit_id = s.organisation_unit_id,
       updated_at           = NOW(),
       updated_by           = 'SYSTEM'
FROM   scheme s
WHERE  p.provider_code = s.scheme_code
  AND  s.organisation_unit_id IS NOT NULL
  AND  p.organisation_unit_id IS DISTINCT FROM s.organisation_unit_id;

UPDATE migration_20261201000002_provider_backup backup
SET applied_org_unit_id = p.organisation_unit_id,
    applied_at = p.updated_at
FROM provider p
WHERE p.uuid = backup.uuid;

-- 4. Fail if a current scheme with an organisation unit lacks a provider
DO $$
DECLARE missing TEXT;
BEGIN
    SELECT string_agg(s.scheme_code, ', ') INTO missing
    FROM scheme s
    WHERE s.is_current
      AND s.organisation_unit_id IS NOT NULL
      AND NOT EXISTS (SELECT 1 FROM provider p WHERE p.provider_code = s.scheme_code);
    IF missing IS NOT NULL THEN
        RAISE EXCEPTION 'Schemes with an organisation unit but without a provider: %', missing;
    END IF;
END $$;

-- ---------------------------------------------------------------------
-- Verification
-- ---------------------------------------------------------------------
-- SELECT s.scheme_code FROM scheme s
-- WHERE s.is_current AND s.organisation_unit_id IS NOT NULL
--   AND NOT EXISTS (SELECT 1 FROM provider p WHERE p.provider_code = s.scheme_code);
