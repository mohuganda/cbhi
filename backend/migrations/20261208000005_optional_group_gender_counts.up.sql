ALTER TABLE "group"
    DROP CONSTRAINT IF EXISTS group_membership_counts_valid,
    ADD CONSTRAINT group_membership_counts_valid CHECK (
        (total_members IS NULL OR total_members >= 0)
        AND (male_members IS NULL OR male_members >= 0)
        AND (female_members IS NULL OR female_members >= 0)
    );
