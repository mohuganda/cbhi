ALTER TABLE "group"
    ADD COLUMN organisation_unit_id bigint REFERENCES organisation_unit_hierrachy(id);
