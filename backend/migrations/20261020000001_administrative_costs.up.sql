-- Applied by hand before golang-migrate was adopted, and already present in
-- db/cbhi.sql, so it is skipped on a database that has the table.
CREATE TABLE IF NOT EXISTS administrative_cost (
    id bigserial PRIMARY KEY,
    organisation_unit_id bigint NOT NULL REFERENCES organisation_unit_hierrachy(id),
    month date NOT NULL CHECK (EXTRACT(DAY FROM month) = 1),
    amount numeric(14,2) NOT NULL CHECK (amount >= 0),
    created_by bigint NOT NULL REFERENCES "user"(id),
    updated_by bigint NOT NULL REFERENCES "user"(id),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (organisation_unit_id, month)
);
