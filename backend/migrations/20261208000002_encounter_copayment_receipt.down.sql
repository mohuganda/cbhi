ALTER TABLE service_encounter
    DROP CONSTRAINT service_encounter_copayment_receipt_check,
    DROP COLUMN copayment_receipt_number;
