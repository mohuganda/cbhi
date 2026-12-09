ALTER TABLE premium_invoice
    DROP CONSTRAINT chk_premium_invoice_status,
    ADD CONSTRAINT chk_premium_invoice_status CHECK (
        status IN ('DRAFT', 'UNPAID', 'PARTIALLY_PAID', 'PAID', 'OVERDUE', 'CANCELLED', 'WAIVED')
    );
