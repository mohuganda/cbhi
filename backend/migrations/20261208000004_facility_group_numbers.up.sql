ALTER TABLE "group" ADD COLUMN facility_group_sequence bigint;

WITH numbered AS (
    SELECT id, row_number() OVER (PARTITION BY organisation_unit_id ORDER BY id) AS sequence
    FROM "group"
    WHERE organisation_unit_id IS NOT NULL
)
UPDATE "group" g
SET facility_group_sequence = numbered.sequence
FROM numbered
WHERE g.id = numbered.id;

ALTER TABLE "group"
    ADD CONSTRAINT group_facility_sequence_check CHECK (
        facility_group_sequence IS NULL OR (organisation_unit_id IS NOT NULL AND facility_group_sequence > 0)
    ),
    ADD CONSTRAINT group_facility_sequence_unique UNIQUE (organisation_unit_id, facility_group_sequence);

CREATE TABLE facility_group_counter (
    organisation_unit_id bigint PRIMARY KEY REFERENCES organisation_unit_hierrachy(id),
    last_number bigint NOT NULL CHECK (last_number > 0)
);

INSERT INTO facility_group_counter (organisation_unit_id, last_number)
SELECT organisation_unit_id, max(facility_group_sequence)
FROM "group"
WHERE facility_group_sequence IS NOT NULL
GROUP BY organisation_unit_id;
