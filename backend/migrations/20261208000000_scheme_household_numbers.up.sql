CREATE TABLE scheme_household_counter (
    scheme_id BIGINT PRIMARY KEY REFERENCES scheme(id),
    household_number INTEGER NOT NULL CHECK (household_number BETWEEN 1 AND 9999)
);

ALTER TABLE policy_member ADD COLUMN household_number INTEGER
    CHECK (household_number BETWEEN 1 AND 9999);
