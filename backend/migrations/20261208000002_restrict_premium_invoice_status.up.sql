-- Enforce the two payment statuses on inserts and updates while preserving
-- historical invoices that already have a legacy status.
ALTER TABLE premium_invoice
    DROP CONSTRAINT chk_premium_invoice_status,
    ADD CONSTRAINT chk_premium_invoice_status CHECK (
        status IS NOT NULL AND status IN ('PAID', 'PARTIALLY_PAID')
    ) NOT VALID;
