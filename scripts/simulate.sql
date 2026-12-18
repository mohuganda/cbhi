-- Simulated CBHI activity for development and demos: four years of households,
-- enrolments, premiums, encounters, groups and administrative costs.
-- NEVER run this against production.
--
--   make db-simulate          remove any earlier simulation, then generate it again
--   make db-simulate-remove   remove the simulation only
--
-- Every generated row has created_by = 'simulator' (administrative costs use
-- facility_key = 'simulator'), so the simulation can be removed without
-- touching real records. The random seed is fixed, so each run produces the
-- same people and amounts. Needs a superuser or the table owner, because the
-- audit triggers are switched off inside the transaction.
\set ON_ERROR_STOP on
BEGIN;

-- The script writes columns and tables from recent migrations; stop early with a clear message otherwise.
DO $$
DECLARE applied bigint; dirty boolean;
BEGIN
    IF to_regclass('public.schema_migrations') IS NULL THEN
        RAISE EXCEPTION 'This database has no schema_migrations table. Load the schema, then run make migrate-up.';
    END IF;
    SELECT version, schema_migrations.dirty INTO applied, dirty FROM schema_migrations LIMIT 1;
    IF dirty THEN
        RAISE EXCEPTION 'Migration % is marked dirty. Fix it (see docs/OPERATIONS.md) before simulating.', applied;
    END IF;
    IF applied IS NULL OR applied < 20261209100002 THEN
        RAISE EXCEPTION 'The database is at migration %, but the simulation needs 20261209100002 or later. Run make migrate-up first.', COALESCE(applied::text, 'none');
    END IF;
END $$;

-- Audit entries for generated rows would all be dated today; skip them.
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['member', 'member_address', 'policy', 'policy_premium', 'policy_service', 'policy_member',
        'premium_invoice', 'premium_payment', 'service_encounter', 'service_utilization', 'provider_service',
        'group', 'group_member', 'group_address', 'administrative_cost'] LOOP
        IF EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid = format('public.%I', t)::regclass AND NOT tgisinternal AND tgname LIKE '%audit%') THEN
            EXECUTE format('ALTER TABLE public.%I DISABLE TRIGGER USER', t);
        END IF;
    END LOOP;
END $$;

-- 1. Remove the previous simulation, including anything since recorded against simulated people or packages.
CREATE TEMP TABLE sim_old_policy ON COMMIT DROP AS SELECT id, scheme_id FROM policy WHERE created_by = 'simulator';
CREATE TEMP TABLE sim_old_member ON COMMIT DROP AS SELECT id FROM member WHERE created_by = 'simulator';
CREATE TEMP TABLE sim_old_enrolment ON COMMIT DROP AS
    SELECT id FROM policy_member WHERE created_by = 'simulator' OR policy_id IN (SELECT id FROM sim_old_policy) OR member_id IN (SELECT id FROM sim_old_member);
CREATE TEMP TABLE sim_old_encounter ON COMMIT DROP AS
    SELECT id FROM service_encounter WHERE created_by = 'simulator' OR policy_member_id IN (SELECT id FROM sim_old_enrolment);
CREATE TEMP TABLE sim_old_group ON COMMIT DROP AS SELECT id, organisation_unit_id FROM "group" WHERE created_by = 'simulator';

DELETE FROM service_utilization WHERE encounter_id IN (SELECT id FROM sim_old_encounter)
    OR policy_service_id IN (SELECT id FROM policy_service WHERE policy_id IN (SELECT id FROM sim_old_policy));
DELETE FROM service_encounter WHERE id IN (SELECT id FROM sim_old_encounter);
DELETE FROM premium_payment WHERE premium_invoice_id IN (SELECT id FROM premium_invoice
    WHERE principal_policy_member_id IN (SELECT id FROM sim_old_enrolment) OR policy_id IN (SELECT id FROM sim_old_policy));
DELETE FROM premium_invoice WHERE principal_policy_member_id IN (SELECT id FROM sim_old_enrolment) OR policy_id IN (SELECT id FROM sim_old_policy);
DELETE FROM group_member WHERE group_id IN (SELECT id FROM sim_old_group) OR member_id IN (SELECT id FROM sim_old_member);
DELETE FROM group_address WHERE group_id IN (SELECT id FROM sim_old_group);
DELETE FROM "group" WHERE id IN (SELECT id FROM sim_old_group);
DELETE FROM policy_member WHERE id IN (SELECT id FROM sim_old_enrolment);
DELETE FROM member_address WHERE member_id IN (SELECT id FROM sim_old_member);
DELETE FROM member_relationship WHERE member_id IN (SELECT id FROM sim_old_member) OR related_member_id IN (SELECT id FROM sim_old_member);
UPDATE "user" SET member_id = NULL WHERE member_id IN (SELECT id FROM sim_old_member);
DELETE FROM member WHERE id IN (SELECT id FROM sim_old_member);
DELETE FROM policy_service WHERE policy_id IN (SELECT id FROM sim_old_policy);
DELETE FROM policy_premium WHERE policy_id IN (SELECT id FROM sim_old_policy);
DELETE FROM policy WHERE id IN (SELECT id FROM sim_old_policy);
DELETE FROM provider_service WHERE created_by = 'simulator';
DELETE FROM administrative_cost WHERE facility_key = 'simulator';

-- Counters go back to the highest number real records use, so the app numbers new records from there.
CREATE TEMP TABLE sim_old_counter ON COMMIT DROP AS
SELECT counter.scheme_id, (SELECT MAX(enrolment.household_number) FROM policy_member enrolment JOIN policy ON policy.id = enrolment.policy_id
    WHERE policy.scheme_id = counter.scheme_id) AS highest
FROM scheme_household_counter counter WHERE counter.scheme_id IN (SELECT scheme_id FROM sim_old_policy);
DELETE FROM scheme_household_counter WHERE scheme_id IN (SELECT scheme_id FROM sim_old_counter WHERE highest IS NULL);
UPDATE scheme_household_counter counter SET household_number = old.highest FROM sim_old_counter old WHERE old.scheme_id = counter.scheme_id AND old.highest IS NOT NULL;
CREATE TEMP TABLE sim_old_group_counter ON COMMIT DROP AS
SELECT counter.organisation_unit_id, (SELECT MAX(facility_group_sequence) FROM "group" WHERE organisation_unit_id = counter.organisation_unit_id) AS highest
FROM facility_group_counter counter WHERE counter.organisation_unit_id IN (SELECT organisation_unit_id FROM sim_old_group);
DELETE FROM facility_group_counter WHERE organisation_unit_id IN (SELECT organisation_unit_id FROM sim_old_group_counter WHERE highest IS NULL);
UPDATE facility_group_counter counter SET last_number = old.highest FROM sim_old_group_counter old WHERE old.organisation_unit_id = counter.organisation_unit_id AND old.highest IS NOT NULL;

\if :{?remove_only}
DO $$ BEGIN RAISE NOTICE 'Simulated data removed.'; END $$;
\else

-- 2. Settings. Twelve facility schemes across regions; missing ones are skipped.
SELECT setseed(0.2022);
CREATE TEMP TABLE sim_settings ON COMMIT DROP AS
SELECT (date_trunc('month', CURRENT_DATE - INTERVAL '4 years'))::date AS start_date, CURRENT_DATE AS today, 3000 AS households;

CREATE TEMP TABLE sim_scheme ON COMMIT DROP AS
WITH wanted(scheme_code, weight) AS (VALUES
    ('KISE', 1.6), ('KIBU', 1.2), ('JINJ', 1.2), ('BETH', 0.9), ('AGON', 1.0), ('NEWL', 0.7),
    ('AMUC', 0.9), ('KAKO', 0.8), ('KIBI', 0.7), ('BUSA', 0.9), ('BUKE', 0.6), ('ELIZ', 0.8))
SELECT scheme.id AS scheme_id, scheme.scheme_code, scheme.organisation_unit_id AS unit_id, wanted.weight,
    (SELECT provider.id FROM provider WHERE provider.organisation_unit_id = scheme.organisation_unit_id AND provider.is_current
        AND LOWER(provider.status) = 'active' ORDER BY provider.id LIMIT 1) AS provider_id,
    -- Price and premium levels differ a little between facilities.
    round((0.85 + random() * 0.4)::numeric, 2) AS price_factor
FROM scheme JOIN wanted ON wanted.scheme_code = scheme.scheme_code
WHERE scheme.is_current AND UPPER(scheme.status) = 'ACTIVE';
DELETE FROM sim_scheme WHERE provider_id IS NULL;

-- The district each facility sits in, for addresses: the level-3 ancestor in the unit tree.
ALTER TABLE sim_scheme ADD COLUMN district text;
UPDATE sim_scheme SET district = (
    WITH RECURSIVE up AS (
        SELECT id, parent_id, hierarchy_level, org_unit_name FROM organisation_unit_hierrachy WHERE id = sim_scheme.unit_id
        UNION ALL SELECT unit.id, unit.parent_id, unit.hierarchy_level, unit.org_unit_name FROM up JOIN organisation_unit_hierrachy unit ON unit.id = up.parent_id
    ) SELECT UPPER(regexp_replace(org_unit_name, ' District$', '')) FROM up WHERE hierarchy_level = 3 LIMIT 1);

CREATE TEMP TABLE sim_location ON COMMIT DROP AS
SELECT sim_scheme.scheme_id, location.*, row_number() OVER (PARTITION BY sim_scheme.scheme_id ORDER BY location.id) AS n,
    COUNT(*) OVER (PARTITION BY sim_scheme.scheme_id) AS total
FROM sim_scheme JOIN location ON UPPER(location.district) = sim_scheme.district AND location.is_current;

-- 3. Packages: a basic and a comprehensive package per scheme, running the whole period.
CREATE TEMP TABLE sim_package ON COMMIT DROP AS
SELECT sim_scheme.*, tier.code AS tier, tier.name, tier.premium * sim_scheme.price_factor AS base_premium, tier.share
FROM sim_scheme CROSS JOIN (VALUES ('BFP', 'Basic Family Package', 60000, 0.65), ('CMP', 'Comprehensive Package', 150000, 0.35)) AS tier(code, name, premium, share);

INSERT INTO policy (policy_code, name, description, scheme_id, effective_date, expiry_date, status, created_by, created_at, updated_at)
SELECT scheme_code || '-' || tier, name,
    CASE tier WHEN 'BFP' THEN 'Outpatient care, laboratory tests, medicines and antenatal visits.'
        ELSE 'Outpatient and inpatient care, maternity, imaging, dental, eye care and ambulance.' END,
    scheme_id, (SELECT start_date FROM sim_settings), NULL, 'ACTIVE', 'simulator',
    (SELECT start_date FROM sim_settings), (SELECT start_date FROM sim_settings)
FROM sim_package;
ALTER TABLE sim_package ADD COLUMN policy_id bigint;
UPDATE sim_package SET policy_id = policy.id FROM policy WHERE policy.created_by = 'simulator' AND policy.policy_code = sim_package.scheme_code || '-' || sim_package.tier;

-- One premium per year, rising about 8% a year; earlier ones are closed off as the app does.
INSERT INTO policy_premium (policy_id, premium_amount, payment_frequency, max_dependants, effective_date, expiry_date, status, created_by, created_at, updated_at)
SELECT policy_id, round(base_premium * power(1.08, year) / 1000) * 1000, 'ANNUALLY', 7,
    (settings.start_date + make_interval(years => year))::date,
    CASE WHEN settings.start_date + make_interval(years => year + 1) > settings.today THEN NULL
        ELSE (settings.start_date + make_interval(years => year + 1) - INTERVAL '1 day')::date END,
    CASE WHEN settings.start_date + make_interval(years => year + 1) > settings.today THEN 'ACTIVE' ELSE 'INACTIVE' END,
    'simulator', settings.start_date + make_interval(years => year), settings.start_date + make_interval(years => year)
FROM sim_package CROSS JOIN sim_settings settings
CROSS JOIN generate_series(0, 4) AS year
WHERE settings.start_date + make_interval(years => year) <= settings.today;

-- Services each package covers, with the share it pays.
CREATE TEMP TABLE sim_service_plan ON COMMIT DROP AS
SELECT service.id AS service_id, plan.*
FROM (VALUES
    ('CONS-001', 10000, true), ('CONS-002', 30000, false), ('CONS-003', 25000, false),
    ('LAB-001', 5000, true), ('LAB-002', 15000, true), ('LAB-003', 8000, true), ('LAB-004', 6000, true), ('LAB-005', 5000, true), ('LAB-006', 7000, true),
    ('IMG-001', 40000, false), ('IMG-002', 50000, false),
    ('MAT-001', 15000, true), ('MAT-002', 150000, false), ('MAT-003', 800000, false), ('MAT-004', 10000, true),
    ('INP-001', 50000, false), ('INP-002', 20000, false),
    ('PROC-001', 120000, false), ('PROC-002', 10000, true), ('PROC-003', 5000, true),
    ('DEN-001', 15000, false), ('DEN-002', 30000, false), ('EYE-001', 20000, false),
    ('PHA-001', 25000, true), ('AMB-001', 100000, false)
) AS plan(service_code, base_price, in_basic)
JOIN service ON service.service_code = plan.service_code AND service.is_current;

INSERT INTO policy_service (policy_id, service_id, coverage_percentage, copayment_amount, quantity_limit, amount_limit, requires_authorization, waiting_period_days, status, created_by, created_at, updated_at)
SELECT package.policy_id, plan.service_id,
    CASE WHEN package.tier = 'CMP' THEN (ARRAY[90, 100, 100])[1 + floor(random() * 3)::int] ELSE (ARRAY[80, 90, 100])[1 + floor(random() * 3)::int] END,
    0, NULL, NULL, false, 0, 'ACTIVE', 'simulator', (SELECT start_date FROM sim_settings), (SELECT start_date FROM sim_settings)
FROM sim_package package JOIN sim_service_plan plan ON package.tier = 'CMP' OR plan.in_basic;

-- Facility tariffs for services they don't price yet.
INSERT INTO provider_service (provider_id, service_id, effective_from, status, remarks, created_by, created_at, updated_at, service_cost)
SELECT sim_scheme.provider_id, plan.service_id, (SELECT start_date FROM sim_settings), 'ACTIVE', 'Simulated tariff', 'simulator',
    (SELECT start_date FROM sim_settings), (SELECT start_date FROM sim_settings), round(plan.base_price * sim_scheme.price_factor / 500) * 500
FROM sim_scheme CROSS JOIN sim_service_plan plan
WHERE NOT EXISTS (SELECT 1 FROM provider_service existing WHERE existing.provider_id = sim_scheme.provider_id AND existing.service_id = plan.service_id
    AND existing.is_current AND LOWER(existing.status) = 'active');

-- 4. Households, joining more often as the schemes grow.
CREATE TEMP TABLE sim_household ON COMMIT DROP AS
WITH weights AS (SELECT scheme_id, weight / SUM(weight) OVER () AS share FROM sim_scheme),
picks AS (
    SELECT n, random() AS scheme_pick, random() AS tier_pick, sqrt(random()) AS time_pick, random() AS size_pick, random() AS renew_seed
    FROM generate_series(1, (SELECT households FROM sim_settings)) AS n
), ranges AS (
    SELECT scheme_id, SUM(share) OVER (ORDER BY scheme_id) - share AS low, SUM(share) OVER (ORDER BY scheme_id) AS high FROM weights
)
SELECT picks.n AS household_id, ranges.scheme_id,
    (SELECT policy_id FROM sim_package WHERE sim_package.scheme_id = ranges.scheme_id AND tier = CASE WHEN picks.tier_pick < 0.65 THEN 'BFP' ELSE 'CMP' END) AS policy_id,
    CASE WHEN picks.tier_pick < 0.65 THEN 'BFP' ELSE 'CMP' END AS tier,
    (settings.start_date + floor(picks.time_pick * (settings.today - settings.start_date))::int) AS join_date,
    -- Dependants: 0 to 7, mostly 2 to 4.
    CASE WHEN size_pick < 0.12 THEN 0 WHEN size_pick < 0.27 THEN 1 WHEN size_pick < 0.47 THEN 2 WHEN size_pick < 0.67 THEN 3
        WHEN size_pick < 0.82 THEN 4 WHEN size_pick < 0.91 THEN 5 WHEN size_pick < 0.97 THEN 6 ELSE 7 END AS dependants,
    renew_seed
FROM picks JOIN ranges ON picks.scheme_pick >= ranges.low AND picks.scheme_pick < ranges.high
CROSS JOIN sim_settings settings;

-- Household numbers continue each scheme's counter.
ALTER TABLE sim_household ADD COLUMN household_number int;
UPDATE sim_household SET household_number = numbered.number FROM (
    SELECT household_id, COALESCE((SELECT household_number FROM scheme_household_counter WHERE scheme_id = sim_household.scheme_id), 0)
        + row_number() OVER (PARTITION BY scheme_id ORDER BY join_date, household_id) AS number
    FROM sim_household) numbered
WHERE numbered.household_id = sim_household.household_id;

-- Years each household stayed enrolled: about 82% renew each year.
CREATE TEMP TABLE sim_household_year ON COMMIT DROP AS
WITH RECURSIVE years AS (
    SELECT household_id, 0 AS year, join_date AS effective_date FROM sim_household
    UNION ALL
    SELECT years.household_id, years.year + 1, (household.join_date + make_interval(years => years.year + 1))::date
    FROM years JOIN sim_household household ON household.household_id = years.household_id
    WHERE household.join_date + make_interval(years => years.year + 1) <= (SELECT today FROM sim_settings)
        AND random() < 0.82
)
SELECT household_id, year, effective_date, (effective_date + INTERVAL '1 year' - INTERVAL '1 day')::date AS expiry_date FROM years;

-- 5. People. Position 1 is the principal, 2 a spouse when there is one, then children, the occasional parent.
CREATE TEMP TABLE sim_person ON COMMIT DROP AS
WITH slots AS (
    -- Draw the numbers here: a window function re-evaluates random() each time it reads a row.
    SELECT household.*, slot, random() AS spouse_pick, random() AS parent_pick, random() AS female_pick
    FROM sim_household household CROSS JOIN LATERAL generate_series(1, household.dependants + 1) AS slot
), roles AS (
    SELECT slots.*,
        CASE WHEN slot = 1 THEN 'PRINCIPAL'
            WHEN slot = 2 AND first_value(spouse_pick) OVER household_rows < 0.75 THEN 'SPOUSE'
            WHEN slot = dependants + 1 AND dependants >= 3 AND parent_pick < 0.12 THEN 'PARENT'
            ELSE 'CHILD' END AS role,
        first_value(female_pick) OVER household_rows AS principal_female_pick
    FROM slots WINDOW household_rows AS (PARTITION BY household_id ORDER BY slot)
)
SELECT row_number() OVER (ORDER BY household_id, slot) AS person_id, household_id, scheme_id, policy_id, join_date, household_number, slot, role,
    CASE role WHEN 'PRINCIPAL' THEN CASE WHEN principal_female_pick < 0.55 THEN 'female' ELSE 'male' END
        WHEN 'SPOUSE' THEN CASE WHEN principal_female_pick < 0.55 THEN 'male' ELSE 'female' END
        ELSE CASE WHEN random() < 0.5 THEN 'female' ELSE 'male' END END AS gender,
    (join_date - make_interval(days => CASE role
        WHEN 'PRINCIPAL' THEN 20 * 365 + floor(random() * 45 * 365)::int
        WHEN 'SPOUSE' THEN 18 * 365 + floor(random() * 45 * 365)::int
        WHEN 'PARENT' THEN 55 * 365 + floor(random() * 30 * 365)::int
        ELSE floor(random() * 18 * 365)::int END))::date AS date_of_birth
FROM roles;

ALTER TABLE sim_person ADD COLUMN member_id bigint, ADD COLUMN suffix text, ADD COLUMN number text, ADD COLUMN deceased_on date, ADD COLUMN first_name text, ADD COLUMN last_name text;
-- Suffixes follow the app: 01 principal, 02 spouse, then 03 onwards.
UPDATE sim_person SET suffix = numbered.suffix FROM (
    SELECT person_id, CASE role WHEN 'PRINCIPAL' THEN '01' WHEN 'SPOUSE' THEN '02'
        ELSE lpad((2 + row_number() OVER (PARTITION BY household_id, role IN ('PRINCIPAL', 'SPOUSE') ORDER BY slot))::text, 2, '0') END AS suffix
    FROM sim_person) numbered WHERE numbered.person_id = sim_person.person_id;
-- UG, the scheme ID as at least two digits, the household as four, then the suffix (as the app formats it).
UPDATE sim_person SET number = 'UG' || CASE WHEN scheme_id < 10 THEN '0' ELSE '' END || scheme_id || lpad(household_number::text, 4, '0') || '-' || suffix;
-- About 1 in 60 older people dies during the period.
UPDATE sim_person SET deceased_on = (join_date + floor(random() * GREATEST((SELECT today FROM sim_settings) - join_date, 1))::int)
WHERE date_of_birth < (SELECT today FROM sim_settings) - 60 * 365 AND random() < 0.06;
UPDATE sim_person SET deceased_on = NULL WHERE deceased_on >= (SELECT today FROM sim_settings);

UPDATE sim_person SET
    first_name = CASE WHEN gender = 'female'
        THEN (ARRAY['Mary','Grace','Sarah','Esther','Florence','Agnes','Ruth','Rose','Jane','Christine','Prossy','Harriet','Juliet','Annet','Brenda',
            'Doreen','Sharon','Joan','Irene','Margaret','Betty','Winnie','Patience','Gloria','Faith','Mercy','Lydia','Josephine','Sylvia','Immaculate',
            'Scovia','Proscovia','Hellen','Rebecca','Stella'])[1 + floor(random() * 35)::int]
        ELSE (ARRAY['John','Joseph','Moses','Isaac','Samuel','David','Peter','Paul','Emmanuel','Robert','Patrick','Richard','Ronald','Brian','Denis',
            'Ivan','Kenneth','Julius','Godfrey','Charles','Fred','Henry','Simon','Geoffrey','Andrew','Daniel','Joel','Allan','Edward','Francis',
            'Hassan','Yusuf','Collins','Herbert','Gerald'])[1 + floor(random() * 35)::int] END,
    last_name = (ARRAY['Mukasa','Nakato','Okello','Achieng','Ssemakula','Nansubuga','Mugisha','Atim','Kato','Namutebi','Ochieng','Kyomuhendo',
        'Tumusiime','Nalubega','Opio','Akello','Byaruhanga','Nakimera','Wasswa','Babirye','Kiggundu','Namubiru','Odongo','Apio','Mwesigwa',
        'Kansiime','Lubega','Nabukenya','Ssali','Auma','Kizza','Nambi','Otim','Lakot','Ainembabazi','Turyahabwe','Wamala','Nankya','Ogwang',
        'Adong','Kakooza','Nalwoga','Mutebi','Asiimwe','Bwambale','Biira','Masereka','Kabugo','Waiswa','Nabirye'])[1 + floor(random() * 50)::int];

INSERT INTO member (number, national_id_number, first_name, last_name, gender, date_of_birth, deceased, date_of_death, primary_phone_number,
    occupation, level_of_education, status, nationality, created_by, created_at, updated_at)
SELECT number,
    -- National IDs only for people 16 or older today; the sequence keeps them unique.
    CASE WHEN date_of_birth <= settings.today - 16 * 365 THEN 'C' || CASE gender WHEN 'female' THEN 'F' ELSE 'M' END || to_char(date_of_birth, 'YY')
        || lpad((person_id * 7919 % 1000000)::text, 6, '0') || chr(65 + floor(random() * 26)::int) || chr(65 + floor(random() * 26)::int) || chr(65 + floor(random() * 26)::int) || chr(65 + floor(random() * 26)::int) END,
    first_name, last_name, gender, date_of_birth, deceased_on IS NOT NULL, deceased_on,
    CASE WHEN date_of_birth <= join_date - 18 * 365 THEN '07' || (ARRAY['0','1','2','4','5','6','7','8'])[1 + floor(random() * 8)::int] || lpad(floor(random() * 10000000)::text, 7, '0') END,
    CASE WHEN date_of_birth > join_date - 5 * 365 THEN NULL WHEN date_of_birth > join_date - 19 * 365 THEN 'Student'
        ELSE (ARRAY['Farmer','Farmer','Farmer','Trader','Trader','Boda boda rider','Teacher','Civil servant','Casual labourer','Tailor','Mechanic',
            'Nurse','Shopkeeper','Fishing','Builder','Hairdresser','Driver','Pastor'])[1 + floor(random() * 18)::int] END,
    CASE WHEN date_of_birth > join_date - 6 * 365 THEN NULL
        ELSE (ARRAY['Primary','Primary','Primary','Secondary','Secondary','Certificate','Diploma','Undergraduate','Postgraduate'])[1 + floor(random() * 9)::int] END,
    'active', 'Ugandan', 'simulator', join_date + make_interval(mins => 480 + floor(random() * 540)::int), join_date + make_interval(mins => 480 + floor(random() * 540)::int)
FROM sim_person CROSS JOIN sim_settings settings
ORDER BY person_id;
UPDATE sim_person SET member_id = member.id FROM member
WHERE member.created_by = 'simulator' AND member.number = sim_person.number;

-- Home addresses in the facility's district.
INSERT INTO member_address (member_id, address_type, country, sub_region, district, county, subcounty, parish, village, is_primary, status, effective_start_date, created_by, created_at, updated_at)
SELECT person.member_id, (SELECT id FROM address_type WHERE code = 'RESIDENTIAL'), 'Uganda', location.sub_region, location.district, location.county,
    location.subcounty, location.parish, location.village, true, 'ACTIVE', person.join_date, 'simulator', person.join_date, person.join_date
FROM (SELECT DISTINCT ON (household_id) household_id, scheme_id, floor(random() * 100000)::int AS pick FROM sim_person ORDER BY household_id) home
JOIN sim_person person ON person.household_id = home.household_id
JOIN sim_location location ON location.scheme_id = home.scheme_id AND location.n = 1 + home.pick % location.total;

-- 6. Enrolments: one per household member per year enrolled; dependants link to that year's principal.
CREATE TEMP TABLE sim_enrolment ON COMMIT DROP AS
SELECT person.person_id, person.member_id, person.household_id, person.role, person.gender, person.date_of_birth, person.deceased_on, person.slot,
    household.policy_id, household.tier, household.scheme_id, year.year, year.effective_date, year.expiry_date
FROM sim_person person JOIN sim_household household ON household.household_id = person.household_id
JOIN sim_household_year year ON year.household_id = person.household_id
WHERE person.deceased_on IS NULL OR person.deceased_on > year.effective_date;
-- A household whose principal died stops renewing.
DELETE FROM sim_enrolment WHERE NOT EXISTS (SELECT 1 FROM sim_enrolment principal WHERE principal.household_id = sim_enrolment.household_id
    AND principal.year = sim_enrolment.year AND principal.role = 'PRINCIPAL');

INSERT INTO policy_member (member_id, relationship_type, is_principal, effective_date, expiry_date, status, policy_id, created_by, created_at, updated_at, dependants_covered, household_number)
SELECT enrolment.member_id, NULL, true, enrolment.effective_date, enrolment.expiry_date, 'active', enrolment.policy_id, 'simulator',
    enrolment.effective_date + INTERVAL '9 hours', enrolment.effective_date + INTERVAL '9 hours',
    (SELECT COUNT(*) FROM sim_enrolment dependant WHERE dependant.household_id = enrolment.household_id AND dependant.year = enrolment.year AND dependant.role <> 'PRINCIPAL'),
    CASE WHEN enrolment.year = 0 THEN household.household_number END
FROM sim_enrolment enrolment JOIN sim_household household ON household.household_id = enrolment.household_id
WHERE enrolment.role = 'PRINCIPAL';
ALTER TABLE sim_enrolment ADD COLUMN enrolment_id bigint, ADD COLUMN principal_enrolment_id bigint;
UPDATE sim_enrolment SET enrolment_id = policy_member.id FROM policy_member
WHERE sim_enrolment.role = 'PRINCIPAL' AND policy_member.created_by = 'simulator' AND policy_member.policy_id = sim_enrolment.policy_id
    AND policy_member.member_id = sim_enrolment.member_id AND policy_member.effective_date = sim_enrolment.effective_date;
UPDATE sim_enrolment SET principal_enrolment_id = principal.enrolment_id FROM sim_enrolment principal
WHERE sim_enrolment.role <> 'PRINCIPAL' AND principal.role = 'PRINCIPAL' AND principal.household_id = sim_enrolment.household_id AND principal.year = sim_enrolment.year;

INSERT INTO policy_member (member_id, relationship_type, is_principal, effective_date, expiry_date, status, policy_id, created_by, created_at, updated_at, principal_policy_member_id, dependants_covered)
SELECT enrolment.member_id, (SELECT id FROM relationship_type WHERE code = enrolment.role), false, enrolment.effective_date, enrolment.expiry_date, 'active',
    enrolment.policy_id, 'simulator', enrolment.effective_date + INTERVAL '9 hours', enrolment.effective_date + INTERVAL '9 hours', enrolment.principal_enrolment_id, 0
FROM sim_enrolment enrolment WHERE enrolment.role <> 'PRINCIPAL';
UPDATE sim_enrolment SET enrolment_id = policy_member.id FROM policy_member
WHERE sim_enrolment.role <> 'PRINCIPAL' AND policy_member.created_by = 'simulator' AND policy_member.policy_id = sim_enrolment.policy_id
    AND policy_member.member_id = sim_enrolment.member_id AND policy_member.effective_date = sim_enrolment.effective_date;

-- 7. Premiums: an invoice per principal enrolment, paid in full (85%) or in part at enrolment, as the app records them.
CREATE TEMP TABLE sim_invoice ON COMMIT DROP AS
SELECT enrolment.enrolment_id, enrolment.policy_id, enrolment.effective_date, enrolment.expiry_date, enrolment.member_id,
    premium.id AS premium_id, premium.premium_amount * (1 + policy_member.dependants_covered) AS amount,
    LEAST((enrolment.effective_date + INTERVAL '1 year' - INTERVAL '1 day')::date, COALESCE(premium.expiry_date, enrolment.expiry_date), enrolment.expiry_date) AS period_end,
    random() < 0.85 AS paid_in_full, 0.3 + random() * 0.5 AS paid_share,
    'INV-' || gen_random_uuid()::text AS invoice_number,
    row_number() OVER (ORDER BY enrolment.effective_date, enrolment.enrolment_id) AS seq
FROM sim_enrolment enrolment
JOIN policy_member ON policy_member.id = enrolment.enrolment_id
JOIN LATERAL (SELECT id, premium_amount, expiry_date FROM policy_premium WHERE policy_premium.policy_id = enrolment.policy_id
    AND policy_premium.effective_date <= enrolment.effective_date AND (policy_premium.expiry_date IS NULL OR policy_premium.expiry_date >= enrolment.effective_date)
    ORDER BY effective_date DESC LIMIT 1) premium ON true
WHERE enrolment.role = 'PRINCIPAL';
ALTER TABLE sim_invoice ADD COLUMN paid numeric;
UPDATE sim_invoice SET paid = CASE WHEN paid_in_full THEN amount ELSE round(amount * paid_share / 1000) * 1000 END;

INSERT INTO premium_invoice (invoice_number, policy_id, principal_policy_member_id, policy_premium_id, billing_period_start, billing_period_end, invoice_date, due_date,
    invoice_amount, total_amount_payable, balance, status, created_by, created_at, updated_at)
SELECT invoice_number, policy_id, enrolment_id, premium_id, effective_date, period_end, effective_date, effective_date,
    amount, amount, amount - paid, CASE WHEN paid = amount THEN 'PAID' ELSE 'PARTIALLY_PAID' END, 'simulator',
    effective_date + INTERVAL '9 hours', effective_date + INTERVAL '9 hours'
FROM sim_invoice;

INSERT INTO premium_payment (premium_invoice_id, receipt_number, payment_reference, payment_date, payment_amount, payment_method, payment_status, paid_by, created_by, created_at)
SELECT premium_invoice.id, 'SIM-' || to_char(sim_invoice.effective_date, 'YYYYMMDD') || '-' || lpad(sim_invoice.seq::text, 6, '0'),
    CASE WHEN payment.method <> 'CASH' THEN lpad(floor(random() * 10000000000)::text, 10, '0') END,
    payment.paid_at, sim_invoice.paid, payment.method, 'COMPLETED', member.first_name || ' ' || member.last_name, 'simulator', payment.paid_at
FROM sim_invoice
JOIN premium_invoice ON premium_invoice.invoice_number = sim_invoice.invoice_number
JOIN member ON member.id = sim_invoice.member_id
CROSS JOIN LATERAL (SELECT CASE WHEN random() < 0.45 THEN 'CASH' WHEN random() < 0.85 THEN 'MOBILE_MONEY' ELSE 'BANK_TRANSFER' END AS method,
    sim_invoice.effective_date + make_interval(mins => 480 + floor(random() * 540)::int) AS paid_at) payment;

-- 8. Encounters at the scheme's facility. Young children, women of child-bearing age and older people visit more often.
CREATE TEMP TABLE sim_encounter ON COMMIT DROP AS
WITH member_years AS (
    SELECT enrolment.*, sim_scheme.provider_id,
        LEAST(enrolment.expiry_date, settings.today, COALESCE(enrolment.deceased_on - 1, settings.today)) AS window_end,
        EXTRACT(YEAR FROM age(enrolment.effective_date, enrolment.date_of_birth)) AS age,
        -- Share of the enrolment year that has passed, so the current year is not over-counted.
        LEAST(1.0, GREATEST(0, LEAST(enrolment.expiry_date, settings.today) - enrolment.effective_date) / 365.0) AS elapsed
    FROM sim_enrolment enrolment JOIN sim_scheme ON sim_scheme.scheme_id = enrolment.scheme_id CROSS JOIN sim_settings settings
    WHERE enrolment.effective_date <= settings.today
), rated AS (
    SELECT member_years.*, CASE WHEN age < 5 THEN 3.2 WHEN age < 18 THEN 1.6 WHEN age >= 60 THEN 2.9
        WHEN gender = 'female' AND age < 46 THEN 2.3 ELSE 1.8 END * elapsed AS rate
    FROM member_years WHERE window_end >= effective_date
), visits AS (
    SELECT rated.*, visit FROM rated
    CROSS JOIN LATERAL generate_series(1, LEAST(8, floor(-ln(1 - random()) * rated.rate + random() * 0.5)::int)) AS visit
)
SELECT row_number() OVER () AS encounter_key, visits.enrolment_id, visits.policy_id, visits.tier, visits.provider_id, visits.gender, visits.age,
    (visits.effective_date + floor(random() * (visits.window_end - visits.effective_date + 1))::int) AS encounter_date, random() AS type_pick, random() AS status_pick
FROM visits;
ALTER TABLE sim_encounter ADD COLUMN encounter_type text, ADD COLUMN started_at timestamp, ADD COLUMN status text, ADD COLUMN encounter_number text, ADD COLUMN encounter_id bigint;
UPDATE sim_encounter SET encounter_type = CASE
    WHEN type_pick < 0.16 THEN CASE WHEN gender = 'female' AND age BETWEEN 18 AND 45 THEN 'MATERNITY' ELSE 'OUTPATIENT' END
    WHEN tier = 'CMP' AND type_pick < 0.23 THEN 'INPATIENT'
    WHEN tier = 'CMP' AND type_pick < 0.28 THEN 'EMERGENCY'
    WHEN tier = 'CMP' AND type_pick < 0.32 THEN 'DIAGNOSTIC'
    WHEN type_pick > 0.95 THEN 'PHARMACY'
    ELSE 'OUTPATIENT' END,
    -- Visits today never start in the future.
    started_at = LEAST(encounter_date + make_interval(mins => 450 + floor(random() * 600)::int), LOCALTIMESTAMP - INTERVAL '5 minutes');
UPDATE sim_encounter SET status = CASE WHEN status_pick < 0.015 THEN 'CANCELLED'
        WHEN encounter_date >= (SELECT today FROM sim_settings) - 1 AND status_pick < 0.6 THEN 'IN_PROGRESS' ELSE 'COMPLETED' END,
    encounter_number = 'ENC-' || to_char(started_at, 'YYYYMMDDHH24MISSMS') || '-' || upper(substr(md5(encounter_key::text || random()::text), 1, 8));

-- Services per visit type: (type, service, chance, most units).
CREATE TEMP TABLE sim_visit_service ON COMMIT DROP AS
SELECT plan.encounter_type, service.id AS service_id, plan.chance, plan.max_quantity
FROM (VALUES
    ('OUTPATIENT', 'CONS-001', 1.0, 1), ('OUTPATIENT', 'LAB-001', 0.45, 1), ('OUTPATIENT', 'LAB-003', 0.12, 1), ('OUTPATIENT', 'LAB-004', 0.08, 1),
    ('OUTPATIENT', 'LAB-006', 0.06, 1), ('OUTPATIENT', 'PHA-001', 0.8, 3), ('OUTPATIENT', 'PROC-003', 0.15, 2), ('OUTPATIENT', 'PROC-002', 0.05, 1),
    ('OUTPATIENT', 'CONS-002', 0.06, 1), ('OUTPATIENT', 'DEN-001', 0.03, 1), ('OUTPATIENT', 'EYE-001', 0.03, 1),
    ('EMERGENCY', 'CONS-003', 1.0, 1), ('EMERGENCY', 'PROC-003', 0.5, 2), ('EMERGENCY', 'PHA-001', 0.9, 3), ('EMERGENCY', 'PROC-001', 0.2, 1),
    ('EMERGENCY', 'AMB-001', 0.25, 1), ('EMERGENCY', 'IMG-001', 0.2, 1),
    ('INPATIENT', 'INP-001', 1.0, 1), ('INPATIENT', 'INP-002', 1.0, 6), ('INPATIENT', 'PHA-001', 0.95, 4), ('INPATIENT', 'LAB-002', 0.7, 1),
    ('INPATIENT', 'LAB-001', 0.5, 1), ('INPATIENT', 'IMG-001', 0.25, 1), ('INPATIENT', 'PROC-001', 0.12, 1),
    ('MATERNITY', 'MAT-001', 0.65, 1), ('MATERNITY', 'LAB-005', 0.3, 1), ('MATERNITY', 'MAT-002', 0.22, 1), ('MATERNITY', 'MAT-003', 0.05, 1),
    ('MATERNITY', 'MAT-004', 0.15, 1), ('MATERNITY', 'IMG-002', 0.2, 1), ('MATERNITY', 'PHA-001', 0.4, 1),
    ('DIAGNOSTIC', 'IMG-002', 0.6, 1), ('DIAGNOSTIC', 'IMG-001', 0.5, 1), ('DIAGNOSTIC', 'LAB-002', 0.6, 1), ('DIAGNOSTIC', 'CONS-002', 0.4, 1),
    ('PHARMACY', 'PHA-001', 1.0, 3)
) AS plan(encounter_type, service_code, chance, max_quantity)
JOIN service ON service.service_code = plan.service_code;

INSERT INTO service_encounter (encounter_number, policy_member_id, provider_id, encounter_type, encounter_date, started_at, completed_at, status, created_at, created_by, updated_at)
SELECT encounter_number, enrolment_id, provider_id, encounter_type, encounter_date, started_at,
    CASE WHEN status = 'COMPLETED' THEN LEAST(LOCALTIMESTAMP, started_at + CASE encounter_type WHEN 'INPATIENT' THEN make_interval(days => 1 + floor(random() * 5)::int)
        ELSE make_interval(mins => 30 + floor(random() * 210)::int) END) END,
    status, started_at, 'simulator', started_at
FROM sim_encounter;
UPDATE sim_encounter SET encounter_id = service_encounter.id FROM service_encounter WHERE service_encounter.encounter_number = sim_encounter.encounter_number;

-- Only services the member's package covers, priced at the facility's tariff.
INSERT INTO service_utilization (encounter_id, service_id, policy_service_id, service_date, quantity, unit_amount, total_amount, coverage_percentage,
    covered_amount, member_amount, status, created_at, created_by, updated_at)
SELECT chosen.encounter_id, chosen.service_id, chosen.policy_service_id, chosen.encounter_date, chosen.quantity, chosen.unit_amount,
    chosen.unit_amount * chosen.quantity, chosen.coverage, round(chosen.unit_amount * chosen.quantity * chosen.coverage / 100),
    chosen.unit_amount * chosen.quantity - round(chosen.unit_amount * chosen.quantity * chosen.coverage / 100), 'RECORDED',
    chosen.started_at + INTERVAL '20 minutes', 'simulator', chosen.started_at + INTERVAL '20 minutes'
FROM (
    SELECT encounter.encounter_id, encounter.encounter_date, encounter.started_at, visit.service_id, policy_service.id AS policy_service_id,
        policy_service.coverage_percentage AS coverage, 1 + floor(random() * visit.max_quantity) AS quantity,
        (SELECT tariff.service_cost FROM provider_service tariff WHERE tariff.provider_id = encounter.provider_id AND tariff.service_id = visit.service_id
            AND tariff.is_current AND LOWER(tariff.status) = 'active' ORDER BY tariff.effective_from DESC, tariff.id DESC LIMIT 1) AS unit_amount,
        visit.chance, random() AS pick
    FROM sim_encounter encounter
    JOIN sim_visit_service visit ON visit.encounter_type = encounter.encounter_type
    JOIN policy_service ON policy_service.policy_id = encounter.policy_id AND policy_service.service_id = visit.service_id
    WHERE encounter.status <> 'CANCELLED'
) chosen
WHERE chosen.unit_amount IS NOT NULL AND chosen.pick < chosen.chance;

-- Every finished visit records at least one service: an antenatal visit or a blood count when the draws picked none.
INSERT INTO service_utilization (encounter_id, service_id, policy_service_id, service_date, quantity, unit_amount, total_amount, coverage_percentage,
    covered_amount, member_amount, status, created_at, created_by, updated_at)
SELECT encounter.encounter_id, policy_service.service_id, policy_service.id, encounter.encounter_date, 1, tariff.service_cost, tariff.service_cost,
    policy_service.coverage_percentage, round(tariff.service_cost * policy_service.coverage_percentage / 100),
    tariff.service_cost - round(tariff.service_cost * policy_service.coverage_percentage / 100), 'RECORDED',
    encounter.started_at + INTERVAL '20 minutes', 'simulator', encounter.started_at + INTERVAL '20 minutes'
FROM sim_encounter encounter
JOIN service ON service.service_code = CASE encounter.encounter_type WHEN 'MATERNITY' THEN 'MAT-001' ELSE 'LAB-002' END
JOIN policy_service ON policy_service.policy_id = encounter.policy_id AND policy_service.service_id = service.id
JOIN LATERAL (SELECT service_cost FROM provider_service WHERE provider_id = encounter.provider_id AND service_id = service.id AND is_current
    AND LOWER(status) = 'active' ORDER BY effective_from DESC, id DESC LIMIT 1) tariff ON true
WHERE encounter.status <> 'CANCELLED' AND NOT EXISTS (SELECT 1 FROM service_utilization WHERE encounter_id = encounter.encounter_id);

-- Some visits carry a flat co-payment at the desk. The co-payments report adds it to each service's member share, so it is separate from them.
UPDATE service_encounter SET copayment_amount = (ARRAY[2000, 3000, 5000])[1 + floor(random() * 3)::int],
    copayment_method = CASE WHEN random() < 0.6 THEN 'CASH' ELSE 'MOBILE_MONEY' END,
    copayment_receipt_number = 'SIM-C' || service_encounter.id
FROM sim_encounter
WHERE sim_encounter.encounter_id = service_encounter.id AND sim_encounter.status = 'COMPLETED' AND sim_encounter.status_pick >= 0.6 AND sim_encounter.status_pick < 0.9;

-- 9. Community groups: three to five per facility, with about 30% of principals as members.
CREATE TEMP TABLE sim_group ON COMMIT DROP AS
SELECT sim_scheme.scheme_id, sim_scheme.scheme_code, sim_scheme.unit_id, n,
    (ARRAY['Boda Boda Riders','Market Vendors','Women Savings Group','Youth Farmers','Teachers SACCO','Fishermen Association','Church Fellowship',
        'Tailors Cooperative','Coffee Growers','Mothers Union'])[1 + (n + sim_scheme.scheme_id::int) % 10] AS kind,
    (SELECT id FROM group_type WHERE type_code = (ARRAY['ASSOCIATION','ASSOCIATION','SAVINGS_GROUP','COMMUNITY_GROUP','SACCO','ASSOCIATION',
        'RELIGIOUS_GROUP','COOPERATIVE','COOPERATIVE','RELIGIOUS_GROUP'])[1 + (n + sim_scheme.scheme_id::int) % 10]) AS group_type_id,
    ((SELECT start_date FROM sim_settings) + floor(random() * ((SELECT today FROM sim_settings) - (SELECT start_date FROM sim_settings)) * 0.7)::int) AS registered_on,
    COALESCE((SELECT last_number FROM facility_group_counter WHERE organisation_unit_id = sim_scheme.unit_id), 0) + n AS sequence
FROM sim_scheme CROSS JOIN LATERAL generate_series(1, 3 + floor(random() * 3)::int) AS n;

INSERT INTO "group" (group_number, group_name, group_type_id, registration_date, registration_number, phone_number, status, created_by, created_at, updated_at,
    organisation_unit_id, facility_group_sequence)
SELECT 'GRP-' || scheme_code || '-' || lpad(sequence::text, 4, '0'), initcap(lower(scheme_code)) || ' ' || kind, group_type_id, registered_on,
    'REG-' || scheme_code || '-' || lpad(sequence::text, 4, '0'), '07' || lpad(floor(random() * 100000000)::text, 8, '0'), 'active', 'simulator',
    registered_on, registered_on, unit_id, sequence
FROM sim_group;
ALTER TABLE sim_group ADD COLUMN group_id bigint;
UPDATE sim_group SET group_id = "group".id FROM "group" WHERE "group".group_number = 'GRP-' || sim_group.scheme_code || '-' || lpad(sim_group.sequence::text, 4, '0');

INSERT INTO group_member (group_id, member_id, member_role, membership_number, join_date, created_by, created_at, updated_at)
SELECT picked.group_id, picked.member_id,
    CASE picked.rank WHEN 1 THEN 'CHAIRPERSON' WHEN 2 THEN 'TREASURER' WHEN 3 THEN 'SECRETARY' ELSE 'MEMBER' END,
    'M' || lpad(picked.rank::text, 4, '0'), picked.join_date, 'simulator', picked.join_date, picked.join_date
FROM (
    SELECT assigned.*, row_number() OVER (PARTITION BY assigned.group_id ORDER BY assigned.join_date, assigned.member_id) AS rank
    FROM (
        SELECT person.member_id, groups.group_id, GREATEST(person.join_date, groups.registered_on) AS join_date
        FROM sim_person person
        CROSS JOIN LATERAL (SELECT group_id, registered_on FROM sim_group WHERE sim_group.scheme_id = person.scheme_id
            ORDER BY md5(person.person_id::text || sim_group.n::text) LIMIT 1) groups
        WHERE person.role = 'PRINCIPAL' AND random() < 0.3
    ) assigned
) picked;
UPDATE "group" SET total_members = counts.total, male_members = counts.male, female_members = counts.female
FROM (SELECT group_member.group_id, COUNT(*) AS total, COUNT(*) FILTER (WHERE member.gender = 'male') AS male, COUNT(*) FILTER (WHERE member.gender = 'female') AS female
    FROM group_member JOIN member ON member.id = group_member.member_id WHERE group_member.created_by = 'simulator' GROUP BY group_member.group_id) counts
WHERE counts.group_id = "group".id;

INSERT INTO group_address (group_id, country, sub_region, district, county, subcounty, parish, village, is_primary, status, effective_start_date, created_by)
SELECT sim_group.group_id, 'Uganda', location.sub_region, location.district, location.county, location.subcounty, location.parish, location.village,
    true, 'ACTIVE', sim_group.registered_on, 'simulator'
FROM sim_group JOIN sim_location location ON location.scheme_id = sim_group.scheme_id AND location.n = 1 + (sim_group.sequence * 7919) % location.total;

-- 10. Monthly administrative costs per facility, recorded by a Scheme Administrator.
INSERT INTO administrative_cost (organisation_unit_id, month, amount, created_by, updated_by, created_at, updated_at, details, scheme_key, facility_key)
SELECT sim_scheme.unit_id, month::date, round((300000 + sim_scheme.scheme_id % 7 * 90000) * sim_scheme.price_factor
        * power(1.06, EXTRACT(YEAR FROM age(month, settings.start_date::timestamp))) * (0.85 + random() * 0.3) / 1000) * 1000,
    admin.id, admin.id, month + INTERVAL '25 days', month + INTERVAL '25 days', NULL, sim_scheme.scheme_id::text, 'simulator'
FROM sim_scheme CROSS JOIN sim_settings settings
CROSS JOIN LATERAL generate_series(settings.start_date::timestamp, date_trunc('month', settings.today::timestamp) - INTERVAL '1 month', INTERVAL '1 month') AS month
CROSS JOIN LATERAL (SELECT "user".id FROM "user" JOIN user_role ON user_role.user_id = "user".id JOIN role ON role.id = user_role.role_id
    WHERE role.role_code = 'SCHEME_ADMINISTRATOR' AND "user".is_current AND (user_role.effective_end_date IS NULL OR user_role.effective_end_date > CURRENT_TIMESTAMP)
    ORDER BY "user".id LIMIT 1) admin
WHERE NOT EXISTS (SELECT 1 FROM administrative_cost existing WHERE existing.organisation_unit_id = sim_scheme.unit_id AND existing.month = month::date);

-- 11. Move the counters past the numbers used, so the app continues from there.
INSERT INTO scheme_household_counter (scheme_id, household_number)
SELECT scheme_id, MAX(household_number) FROM sim_household GROUP BY scheme_id
ON CONFLICT (scheme_id) DO UPDATE SET household_number = GREATEST(scheme_household_counter.household_number, EXCLUDED.household_number);
INSERT INTO facility_group_counter (organisation_unit_id, last_number)
SELECT unit_id, MAX(sequence) FROM sim_group GROUP BY unit_id
ON CONFLICT (organisation_unit_id) DO UPDATE SET last_number = GREATEST(facility_group_counter.last_number, EXCLUDED.last_number);

SELECT 'schemes' AS simulated, COUNT(*) AS total FROM sim_scheme
UNION ALL SELECT 'households', COUNT(*) FROM sim_household
UNION ALL SELECT 'members', COUNT(*) FROM member WHERE created_by = 'simulator'
UNION ALL SELECT 'enrolments', COUNT(*) FROM policy_member WHERE created_by = 'simulator'
UNION ALL SELECT 'invoices', COUNT(*) FROM premium_invoice WHERE created_by = 'simulator'
UNION ALL SELECT 'payments', COUNT(*) FROM premium_payment WHERE created_by = 'simulator'
UNION ALL SELECT 'encounters', COUNT(*) FROM service_encounter WHERE created_by = 'simulator'
UNION ALL SELECT 'services used', COUNT(*) FROM service_utilization WHERE created_by = 'simulator'
UNION ALL SELECT 'groups', COUNT(*) FROM "group" WHERE created_by = 'simulator'
UNION ALL SELECT 'administrative costs', COUNT(*) FROM administrative_cost WHERE facility_key = 'simulator';
\endif

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['member', 'member_address', 'policy', 'policy_premium', 'policy_service', 'policy_member',
        'premium_invoice', 'premium_payment', 'service_encounter', 'service_utilization', 'provider_service',
        'group', 'group_member', 'group_address', 'administrative_cost'] LOOP
        EXECUTE format('ALTER TABLE public.%I ENABLE TRIGGER USER', t);
    END LOOP;
END $$;
COMMIT;
