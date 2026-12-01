-- Enrolment code, its validation, the frontend and the premium payments
-- report all use the invoice status WAIVED, but the check constraint did not
-- allow it, so every waived enrolment failed and was rolled back.
ALTER TABLE premium_invoice DROP CONSTRAINT IF EXISTS chk_premium_invoice_status;
ALTER TABLE premium_invoice ADD CONSTRAINT chk_premium_invoice_status CHECK (
    status IN ('DRAFT', 'UNPAID', 'PARTIALLY_PAID', 'PAID', 'OVERDUE', 'CANCELLED', 'WAIVED')
);
