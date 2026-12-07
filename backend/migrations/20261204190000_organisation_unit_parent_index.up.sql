-- Every scope check walks the unit tree through parent_id (AccessibleUnits).
-- Measured on 11,432 units: a facility user's scope 2.2 ms -> 0.13 ms,
-- national scope 22 ms -> 15 ms. A stored ancestry path was not worth it:
-- national scope is every unit either way (Task 49).
CREATE INDEX IF NOT EXISTS idx_organisation_unit_hierrachy_parent_id ON organisation_unit_hierrachy (parent_id);
