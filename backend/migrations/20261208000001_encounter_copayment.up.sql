ALTER TABLE service_encounter
    ADD COLUMN copayment_amount numeric(12, 2),
    ADD COLUMN copayment_method text,
    ADD CONSTRAINT service_encounter_copayment_check CHECK (
        (copayment_amount IS NULL AND copayment_method IS NULL)
        OR (
            copayment_amount IS NOT NULL AND copayment_amount > 0 AND copayment_amount <> 'NaN'::numeric
            AND copayment_method IS NOT NULL
            AND copayment_method IN ('CASH', 'MOBILE_MONEY', 'BANK_TRANSFER', 'CARD', 'CHEQUE')
        )
    );
