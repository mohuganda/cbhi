-- A member has at most one current group membership (Task 54).
-- End every current membership except each member's latest.
UPDATE group_member gm
SET is_current = FALSE,
    exit_date = GREATEST(gm.join_date, LEAST(COALESCE(gm.exit_date, CURRENT_DATE), CURRENT_DATE)),
    updated_by = 'migration', updated_at = CURRENT_TIMESTAMP
WHERE gm.is_current AND EXISTS (
    SELECT 1 FROM group_member newer
    WHERE newer.member_id = gm.member_id AND newer.is_current
      AND (newer.join_date, newer.id) > (gm.join_date, gm.id));

CREATE UNIQUE INDEX IF NOT EXISTS group_member_one_current_per_member
    ON group_member (member_id) WHERE is_current;
