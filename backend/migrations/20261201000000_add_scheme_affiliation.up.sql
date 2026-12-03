-- =====================================================================
-- Migration : Add affiliation to scheme
-- Source    : MOH_List_of_HFs_for_CBHI_Scale_YR1_Final.xlsx
-- Date      : 2026-12-01
-- Notes     : Matches on scheme_code. Schemes not in the MoH list
--             (BEVE, KIKA, KISE) are left NULL.
--             Affiliation values: UCMB, UMMB, UOMB, UPMB
-- =====================================================================

-- 1. Add column
ALTER TABLE scheme
    ADD COLUMN IF NOT EXISTS affiliation VARCHAR(10);

-- 2. Restrict to valid values
ALTER TABLE scheme DROP CONSTRAINT IF EXISTS chk_scheme_affiliation;
ALTER TABLE scheme
    ADD CONSTRAINT chk_scheme_affiliation
    CHECK (affiliation IS NULL OR affiliation IN ('UCMB', 'UMMB', 'UOMB', 'UPMB'));

COMMENT ON COLUMN scheme.affiliation IS
    'Medical bureau affiliation: UCMB (Catholic), UMMB (Muslim), UOMB (Orthodox), UPMB (Protestant)';

-- 3. Populate (144 schemes)
UPDATE scheme s
SET    affiliation = v.affiliation,
       updated_at  = NOW()
FROM (VALUES
    ('ABED', 'UCMB'),
    ('BISH', 'UCMB'),
    ('KACH', 'UCMB'),
    ('KYEI', 'UCMB'),
    ('MIRE', 'UCMB'),
    ('ELIZ', 'UCMB'),
    ('BUHA', 'UCMB'),
    ('FRAN', 'UCMB'),
    ('FRAA', 'UCMB'),
    ('NYAK', 'UCMB'),
    ('RANC', 'UCMB'),
    ('MARY', 'UCMB'),
    ('BUTA', 'UCMB'),
    ('KAKO', 'UCMB'),
    ('KIBI', 'UCMB'),
    ('NKOZ', 'UCMB'),
    ('RUSH', 'UCMB'),
    ('RWES', 'UPMB'),
    ('SAID', 'UMMB'),
    ('FFRA', 'UCMB'),
    ('JOSE', 'UCMB'),
    ('KIZI', 'UCMB'),
    ('DANI', 'UCMB'),
    ('NAMU', 'UCMB'),
    ('ORUN', 'UCMB'),
    ('PADI', 'UCMB'),
    ('RUBA', 'UCMB'),
    ('BULU', 'UCMB'),
    ('AHMA', 'UMMB'),
    ('KEVI', 'UCMB'),
    ('KYOT', 'UMMB'),
    ('KIZB', 'UCMB'),
    ('OLDX', 'UMMB'),
    ('VILL', 'UCMB'),
    ('NIZW', 'UMMB'),
    ('ALXX', 'UMMB'),
    ('PAKE', 'UMMB'),
    ('KIBU', 'UMMB'),
    ('ISLA', 'UMMB'),
    ('HOLY', 'UOMB'),
    ('HOLI', 'UOMB'),
    ('DRXX', 'UOMB'),
    ('MART', 'UOMB'),
    ('ALLX', 'UPMB'),
    ('AZUR', 'UPMB'),
    ('BETH', 'UPMB'),
    ('AGON', 'UPMB'),
    ('KANA', 'UCMB'),
    ('BUSH', 'UPMB'),
    ('COUX', 'UPMB'),
    ('EBEN', 'UPMB'),
    ('KABI', 'UPMB'),
    ('JOHN', 'UOMB'),
    ('KLAU', 'UOMB'),
    ('AMUD', 'UPMB'),
    ('KIDA', 'UPMB'),
    ('KARI', 'UPMB'),
    ('KIJU', 'UPMB'),
    ('KISI', 'UPMB'),
    ('KISY', 'UPMB'),
    ('KUMI', 'UPMB'),
    ('MMAK', 'UPMB'),
    ('MMUK', 'UPMB'),
    ('NAMI', 'UPMB'),
    ('NNAM', 'UPMB'),
    ('NEWL', 'UPMB'),
    ('NGOR', 'UPMB'),
    ('RAPH', 'UPMB'),
    ('RUHA', 'UPMB'),
    ('RURA', 'UPMB'),
    ('RWEN', 'UPMB'),
    ('JOHK', 'UPMB'),
    ('JJOH', 'UPMB'),
    ('DOUB', 'UPMB'),
    ('PAUL', 'UPMB'),
    ('KDDO', 'UPMB'),
    ('MURU', 'UPMB'),
    ('AKIS', 'UPMB'),
    ('NDEJ', 'UPMB'),
    ('BUKE', 'UCMB'),
    ('BUSA', 'UCMB'),
    ('KINA', 'UCMB'),
    ('KITA', 'UCMB'),
    ('LUCI', 'UCMB'),
    ('MACF', 'UPMB'),
    ('KARU', 'UCMB'),
    ('LUKE', 'UCMB'),
    ('KAKA', 'UCMB'),
    ('RUGA', 'UPMB'),
    ('NYAM', 'UCMB'),
    ('CYPR', 'UCMB'),
    ('STEL', 'UCMB'),
    ('ADJU', 'UCMB'),
    ('BUJU', 'UCMB'),
    ('MUSH', 'UCMB'),
    ('BITO', 'UCMB'),
    ('NNYA', 'UCMB'),
    ('KIRI', 'UMMB'),
    ('LILL', 'UMMB'),
    ('LAMB', 'UMMB'),
    ('JINJ', 'UMMB'),
    ('JOIN', 'UMMB'),
    ('MITY', 'UMMB'),
    ('KILE', 'UOMB'),
    ('KRIS', 'UOMB'),
    ('AMUC', 'UPMB'),
    ('BISB', 'UPMB'),
    ('BUKA', 'UPMB'),
    ('BUTI', 'UPMB'),
    ('FAIT', 'UPMB'),
    ('GOLI', 'UPMB'),
    ('IBAN', 'UPMB'),
    ('KABA', 'UPMB'),
    ('ISHA', 'UPMB'),
    ('KAGA', 'UPMB'),
    ('KOBO', 'UCMB'),
    ('MBAR', 'UMMB'),
    ('MUKO', 'UCMB'),
    ('NAKA', 'UMMB'),
    ('PADR', 'UCMB'),
    ('HOPE', 'UPMB'),
    ('ALOI', 'UCMB'),
    ('KANY', 'UPMB'),
    ('KATU', 'UPMB'),
    ('KOLO', 'UPMB'),
    ('MANT', 'UPMB'),
    ('YAKI', 'UPMB'),
    ('JAME', 'UPMB'),
    ('PAGX', 'UPMB'),
    ('MUKC', 'UPMB'),
    ('KKAB', 'UPMB'),
    ('MASI', 'UPMB'),
    ('LOTI', 'UPMB'),
    ('AKIN', 'UPMB'),
    ('RUTA', 'UPMB'),
    ('KATI', 'UPMB'),
    ('KITO', 'UPMB'),
    ('NABI', 'UPMB'),
    ('NORT', 'UPMB'),
    ('KULU', 'UPMB'),
    ('KIWO', 'UPMB'),
    ('MAKO', 'UPMB'),
    ('MITA', 'UPMB'),
    ('YAKA', 'UPMB')
) AS v(scheme_code, affiliation)
WHERE  s.scheme_code = v.scheme_code
  AND  s.affiliation IS DISTINCT FROM v.affiliation;

-- 4. Index for filtering/reporting by affiliation
CREATE INDEX IF NOT EXISTS idx_scheme_affiliation ON scheme (affiliation);

-- ---------------------------------------------------------------------
-- Verification (run after migration)
-- ---------------------------------------------------------------------
-- SELECT affiliation, COUNT(*) FROM scheme GROUP BY affiliation ORDER BY 1;
--   expected: UCMB 50, UMMB 17, UOMB 8, UPMB 69, NULL 3
