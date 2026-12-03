ALTER TABLE "group"
    DROP CONSTRAINT IF EXISTS group_membership_counts_valid,
    DROP COLUMN IF EXISTS female_members,
    DROP COLUMN IF EXISTS male_members,
    DROP COLUMN IF EXISTS total_members;
