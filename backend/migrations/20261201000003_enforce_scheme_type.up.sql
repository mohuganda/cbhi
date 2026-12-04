-- Enforce allowed types on writes while preserving existing scheme data.
ALTER TABLE scheme
    ADD CONSTRAINT scheme_type_allowed
    CHECK (scheme_type IS NOT NULL AND scheme_type IN ('FACILITY', 'COMMUNITY'))
    NOT VALID;
