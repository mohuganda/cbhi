ALTER TABLE service_encounter
    DROP CONSTRAINT service_encounter_copayment_check,
    DROP COLUMN copayment_method,
    DROP COLUMN copayment_amount;
