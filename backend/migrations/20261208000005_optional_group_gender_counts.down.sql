-- Preserve counts recorded under the relaxed constraint on rollback.
ALTER TABLE "group"
    DROP CONSTRAINT group_membership_counts_valid,
    ADD CONSTRAINT group_membership_counts_valid CHECK (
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
    ) NOT VALID;
