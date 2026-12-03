package repository

// paidCover is a SQL condition that is true when the enrolment aliased pm has
// paid cover (Task 62): the latest premium invoice of its principal (the
// enrolment itself for a principal) is PAID or WAIVED. Enrolments whose
// principal has no invoice at all, from before payments were recorded at
// enrolment, keep their cover.
func paidCover(pm string) string {
	principal := "COALESCE(" + pm + ".principal_policy_member_id, " + pm + ".id)"
	return `(NOT EXISTS (SELECT 1 FROM premium_invoice cover_invoice WHERE cover_invoice.principal_policy_member_id = ` + principal + `)
	OR (SELECT UPPER(latest_invoice.status) FROM premium_invoice latest_invoice
		WHERE latest_invoice.principal_policy_member_id = ` + principal + `
		ORDER BY latest_invoice.billing_period_start DESC, latest_invoice.id DESC LIMIT 1) IN ('PAID', 'WAIVED'))`
}
