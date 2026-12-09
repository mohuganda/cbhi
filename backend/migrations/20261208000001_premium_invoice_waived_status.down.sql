-- Restore the previous status list. NOT VALID keeps rollback possible when
-- WAIVED invoices already exist; new rows are still checked.
ALTER TABLE premium_invoice DROP CONSTRAINT IF EXISTS chk_premium_invoice_status;
ALTER TABLE premium_invoice ADD CONSTRAINT chk_premium_invoice_status CHECK (
    status IN ('DRAFT', 'UNPAID', 'PARTIALLY_PAID', 'PAID', 'OVERDUE', 'CANCELLED')
) NOT VALID;
