# Report code organization

Place new report-specific files in a `reports` folder in the relevant application layer:

- `backend/internal/handler/reports/`: authenticated HTTP report handlers.
- `backend/internal/repository/reports/`: report queries and result types.
- `backend/tests/repository/reports/`: report query tests.
- `frontend/src/api/reports/`: report API clients and response types.
- `frontend/src/components/reports/`: report views, styles, and data helpers.
- `frontend/tests/reports/`: report tests.

If a report needs a new layer (for example, a service), create a `reports` folder within that layer as well. Keep shared authentication, database interfaces, organisation access rules, and general resource management in their existing packages. Register report handlers with the existing protected middleware in `backend/internal/server/server.go`.

The Overview and Membership reports retain their existing `/api/v1/dashboard` and `/api/v1/dashboard/membership` endpoints.

Run `npm --prefix frontend run build`, `npm --prefix frontend test`, and `go test ./...` from `backend` after changing report code. Database integration tests require `CBHI_INTEGRATION_TESTS=1` and `DATABASE_URL`.

## Premium payments report

`GET /api/v1/dashboard/premium-payments?start=YYYY-MM-DD&end=YYYY-MM-DD` uses the same assigned organisation hierarchy and one-year date-range validation as Overview. The Premium payments tab shares the header dates, geography, refresh, and export controls. Its default view includes members with positive completed payments; the status selector also exposes invoice records without payments.

Each detail row represents one completed payment allocated to one member. The divisor is the number of distinct current members linked to the invoice's principal enrollment and package, overlapping its billing period. Failed payments, payments after the selected end date, and cancelled/void invoices are excluded. Multiple receipts remain separate and retain their own payment date and method. Invoice-only rows have zero paid amount and use invoice date. Members without invoices cannot be classified as unpaid by this report.

Payment status is calculated as of the period end from completed receipts and the invoice payable amount: Paid, Partial, Overdue, or Unpaid. A partially paid invoice remains Partial after its due date. Zero-payable invoices appear as Waived/free; this does not assert that a waiver approval exists. New enrollments record either PAID or PARTIALLY_PAID. Co-payments belong to service utilization rather than premium invoices and are excluded. The UI's payment methods are Cash, Mobile Money, Bank Transfer, Card, and Cheque; it does not identify Visa separately from Card. Other recorded methods are preserved.

Grouping supports multiple dimensions. Paid amounts sum member allocations; member and payment counts are distinct within each group. These counts are not additive across groups when a member or household payment appears in more than one group. Multiple group memberships are presented as one combined group label to avoid multiplying payments. Facility metadata is read when recorded and otherwise left blank. Age is calculated at the selected period end. Table and CSV dates use dd-mm-yyyy, with sex shown as M/F.

The isolated PostgreSQL fixture in `backend/tests/repository/reports/premium_payments_test.go` verifies household allocation, multiple receipts, cutoff dates, failed payments, invoice statuses, duplicate organisation assignments, and denied organisation access.

## Service utilization report

`GET /api/v1/dashboard/service-utilization?start=YYYY-MM-DD&end=YYYY-MM-DD` returns one row per non-cancelled service in a completed encounter, within the user's assigned provider facility hierarchy. The dashboard tab supports date and geography filters, refresh, pagination, and CSV export. Treatment cost is the full recorded charge (`total_amount`), with age and group membership evaluated at service date. Service category uses the service catalogue's recorded service type; outpatient and inpatient encounters display as OPD and IPD, and other encounter types retain their values.

Diagnosis and referral are not currently captured by the encounter workflow. They display as “Not recorded” when absent; the report reads these attributes if present on the encounter record. Missing referral is never interpreted as No. Multiple services remain separate so their costs are not duplicated by group membership. The database integration fixture checks facility access, overlapping assignments, date boundaries, age, costs, and cancelled/incomplete encounters.
