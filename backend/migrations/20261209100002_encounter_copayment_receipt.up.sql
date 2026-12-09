ALTER TABLE service_encounter
    ADD COLUMN copayment_receipt_number varchar(64),
    ADD CONSTRAINT service_encounter_copayment_receipt_check CHECK (
        copayment_receipt_number IS NULL
        OR (copayment_amount IS NOT NULL AND btrim(copayment_receipt_number) <> '')
    );
