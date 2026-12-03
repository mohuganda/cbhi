-- Applied by hand before golang-migrate was adopted, and already present in
-- db/cbhi.sql, so every statement is safe to run on a database that has it.
ALTER TABLE "group"
    ADD COLUMN IF NOT EXISTS total_members integer,
    ADD COLUMN IF NOT EXISTS male_members integer,
    ADD COLUMN IF NOT EXISTS female_members integer;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'group_membership_counts_valid' AND conrelid = '"group"'::regclass
    ) THEN
        ALTER TABLE "group" ADD CONSTRAINT group_membership_counts_valid CHECK (
            (total_members IS NULL AND male_members IS NULL AND female_members IS NULL)
            OR (
                total_members IS NOT NULL AND total_members >= 0
                AND (
                    (male_members IS NULL AND female_members IS NULL)
                    OR (
                        male_members IS NOT NULL AND female_members IS NOT NULL
                        AND male_members >= 0 AND female_members >= 0
                        AND total_members::bigint = male_members::bigint + female_members::bigint
                    )
                )
            )
        );
    END IF;
END
$$;
