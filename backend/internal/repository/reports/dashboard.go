package reports

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

func DashboardHierarchy(ctx context.Context, db repository.DBTX, userID int64) ([]repository.OrganisationUnit, error) {
	rows, err := db.Query(ctx, repository.AssignedOrganisationHierarchy+`, ancestors(id) AS (
 SELECT id FROM accessible UNION SELECT unit.parent_id FROM organisation_unit_hierrachy unit
 JOIN ancestors ON ancestors.id=unit.id WHERE unit.parent_id IS NOT NULL
 ) SELECT unit.id, unit.org_unit_uid, unit.org_unit_name, unit.hierarchy_level, unit.parent_id
 FROM organisation_unit_hierrachy unit JOIN ancestors ON ancestors.id=unit.id
 WHERE unit.is_current=TRUE AND unit.status='ACTIVE' ORDER BY unit.hierarchy_level,unit.org_unit_name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	units := make([]repository.OrganisationUnit, 0)
	for rows.Next() {
		var unit repository.OrganisationUnit
		if err := rows.Scan(&unit.ID, &unit.UID, &unit.Name, &unit.Level, &unit.ParentID); err != nil {
			return nil, err
		}
		units = append(units, unit)
	}
	return units, rows.Err()
}

type DashboardUnitCount struct {
	UnitID int64 `json:"unit_id"`
	Count  int64 `json:"count"`
}

func DashboardImplementingFacilities(ctx context.Context, db repository.DBTX, userID int64) ([]DashboardUnitCount, error) {
	rows, err := db.Query(ctx, repository.AssignedOrganisationHierarchy+`
        SELECT p.organisation_unit_id, COUNT(*)
        FROM provider p
        JOIN accessible ON accessible.id = p.organisation_unit_id
        WHERE p.is_current = TRUE AND EXISTS (
            SELECT 1 FROM scheme s
            WHERE s.organisation_unit_id = p.organisation_unit_id
                AND s.is_current = TRUE AND s.is_active = TRUE AND LOWER(s.status) = 'active'
        )
        GROUP BY p.organisation_unit_id`, userID)
	return scanDashboardUnitCounts(rows, err)
}

// DashboardFacilityGroups returns one count per directly assigned facility
// only when all active assignments are at facility level.
func DashboardFacilityGroups(ctx context.Context, db repository.DBTX, userID int64) ([]DashboardUnitCount, error) {
	rows, err := db.Query(ctx, `WITH assigned AS (`+repository.AssignedOrganisationUnits+`)
		SELECT assigned.id, COUNT(g.organisation_unit_id)
		FROM assigned
		LEFT JOIN "group" g ON g.organisation_unit_id = assigned.id AND g.is_current = TRUE
		WHERE assigned.hierarchy_level = 6
		  AND NOT EXISTS (SELECT 1 FROM assigned WHERE hierarchy_level IS DISTINCT FROM 6)
		GROUP BY assigned.id
		ORDER BY assigned.id`, userID)
	return scanDashboardUnitCounts(rows, err)
}

func scanDashboardUnitCounts(rows pgx.Rows, err error) ([]DashboardUnitCount, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make([]DashboardUnitCount, 0)
	for rows.Next() {
		var count DashboardUnitCount
		if err := rows.Scan(&count.UnitID, &count.Count); err != nil {
			return nil, err
		}
		counts = append(counts, count)
	}
	return counts, rows.Err()
}

type DashboardUnit struct {
	UnitID       int64   `json:"unit_id"`
	Registered   int64   `json:"registered"`
	Enrolled     int64   `json:"enrolled"`
	Active       int64   `json:"active"`
	Users        int64   `json:"service_users"`
	Premiums     float64 `json:"premiums"`
	ServiceCosts float64 `json:"service_costs"`
	Cohort       int64   `json:"cohort"`
	Retained     int64   `json:"retained"`
	Trend        []byte  `json:"-"`
	Demographics []byte  `json:"-"`
}

// Aggregate within the same assigned hierarchy used by member access. Members
// enrolled in multiple schemes are attributed to their latest active enrollment.
func Dashboard(ctx context.Context, db repository.DBTX, userID int64, start, end string) ([]DashboardUnit, error) {
	rows, err := db.Query(ctx, repository.AssignedOrganisationHierarchy+`, scoped_enrollments AS (
 SELECT pm.*, s.organisation_unit_id AS unit_id, p.status AS policy_status, p.effective_date AS policy_start, p.expiry_date AS policy_end
 FROM policy_member pm JOIN policy p ON p.id=pm.policy_id AND p.is_current=TRUE
 JOIN scheme s ON s.id=p.scheme_id AND s.is_current=TRUE
 JOIN accessible a ON a.id=s.organisation_unit_id WHERE pm.is_current=TRUE
), enrolled AS (
 SELECT DISTINCT ON (m.id) m.id, m.status, pm.unit_id,
 (SELECT MIN(effective_date) FROM scoped_enrollments WHERE member_id=m.id) AS first_date,
 (LOWER(m.status)='active' AND NOT m.deceased AND LOWER(pm.status)='active' AND (pm.expiry_date IS NULL OR pm.expiry_date >= $3::date)
 AND LOWER(pm.policy_status)='active' AND pm.policy_start <= $3::date AND (pm.policy_end IS NULL OR pm.policy_end >= $3::date)) AS active,
 EXISTS(SELECT 1 FROM scoped_enrollments previous WHERE previous.member_id=m.id AND previous.effective_date < $2::date AND (previous.expiry_date IS NULL OR previous.expiry_date >= $2::date-1)) AS cohort
 FROM member m JOIN scoped_enrollments pm ON pm.member_id=m.id
 WHERE m.is_current=TRUE AND pm.effective_date<=$3::date
 ORDER BY m.id, (LOWER(pm.status)='active' AND (pm.expiry_date IS NULL OR pm.expiry_date >= $3::date) AND LOWER(pm.policy_status)='active' AND pm.policy_start<=$3::date AND (pm.policy_end IS NULL OR pm.policy_end >= $3::date)) DESC, pm.effective_date DESC, pm.id DESC
), registrations AS (
 SELECT id, unit_id FROM enrolled
 UNION ALL
 SELECT m.id, affiliation.unit_id
 FROM member m
 JOIN LATERAL (
 SELECT membership.organisation_unit_id AS unit_id
 FROM "user" creator
 JOIN user_organization membership ON membership.user_id=creator.id
 JOIN accessible a ON a.id=membership.organisation_unit_id
 WHERE creator.username=m.created_by AND creator.is_current=TRUE
 AND membership.status='ACTIVE' AND membership.effective_from<=CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to>=CURRENT_DATE)
 ORDER BY membership.organisation_unit_id DESC LIMIT 1
 ) affiliation ON TRUE
 WHERE m.is_current=TRUE AND (m.created_at IS NULL OR m.created_at < $3::date+1)
 AND NOT EXISTS (SELECT 1 FROM policy_member pm WHERE pm.member_id=m.id AND pm.is_current=TRUE)
), registered_totals AS (
 SELECT unit_id, COUNT(*) AS registered FROM registrations GROUP BY unit_id
), usage AS (
 SELECT e.id, SUM(u.covered_amount) AS cost
 FROM enrolled e JOIN scoped_enrollments pm ON pm.member_id=e.id
 JOIN service_encounter encounter ON encounter.policy_member_id=pm.id AND encounter.is_current=TRUE AND encounter.status='COMPLETED'
 JOIN service_utilization u ON u.encounter_id=encounter.id AND u.is_current=TRUE AND u.status<>'CANCELLED'
 WHERE u.service_date BETWEEN $2::date AND $3::date GROUP BY e.id
), payments AS (
 SELECT pm.member_id, SUM(pay.payment_amount) AS amount
 FROM premium_payment pay JOIN premium_invoice invoice ON invoice.id=pay.premium_invoice_id
 JOIN scoped_enrollments pm ON pm.id=invoice.principal_policy_member_id
 WHERE pay.payment_status='COMPLETED' AND pay.payment_date >= $2::date AND pay.payment_date < $3::date+1
 GROUP BY pm.member_id
) , enrollment_totals AS (
 SELECT e.unit_id, COUNT(*) AS enrolled, COUNT(*) FILTER (WHERE e.active) AS active,
 COUNT(*) FILTER (WHERE e.active AND usage.id IS NOT NULL) AS users,
 COALESCE(SUM(payments.amount),0) AS premiums, COALESCE(SUM(usage.cost),0) AS costs,
 COUNT(*) FILTER (WHERE e.cohort) AS cohort, COUNT(*) FILTER (WHERE e.cohort AND e.active) AS retained,
 (SELECT COALESCE(json_agg(months),'[]'::json) FROM (
 SELECT to_char(month,'YYYY-MM') AS month,
 (SELECT COUNT(*) FROM enrolled m WHERE m.unit_id=e.unit_id AND m.first_date < month+INTERVAL '1 month' AND m.first_date<=$3::date) AS enrolled
 FROM generate_series(date_trunc('month',$2::date),date_trunc('month',$3::date),INTERVAL '1 month') month
 ORDER BY month) months) AS trend
 FROM enrolled e LEFT JOIN usage ON usage.id=e.id LEFT JOIN payments ON payments.member_id=e.id
 GROUP BY e.unit_id
)
 SELECT COALESCE(r.unit_id,e.unit_id), COALESCE(r.registered,0),
 COALESCE(e.enrolled,0), COALESCE(e.active,0), COALESCE(e.users,0),
 COALESCE(e.premiums,0), COALESCE(e.costs,0), COALESCE(e.cohort,0), COALESCE(e.retained,0), COALESCE(e.trend,'[]'::json),
 (SELECT COALESCE(json_agg(buckets ORDER BY dimension,label),'[]'::json) FROM (
 SELECT category.dimension, category.label, COUNT(*) AS count
 FROM registrations registration JOIN member m ON m.id=registration.id
 CROSS JOIN LATERAL (VALUES
 ('age', CASE
 WHEN m.date_of_birth IS NULL OR m.date_of_birth > $3::date THEN 'Unknown'
 WHEN EXTRACT(YEAR FROM age($3::date,m.date_of_birth)) < 5 THEN '0–4'
 WHEN EXTRACT(YEAR FROM age($3::date,m.date_of_birth)) < 10 THEN '5–9'
 WHEN EXTRACT(YEAR FROM age($3::date,m.date_of_birth)) < 15 THEN '10–14'
 WHEN EXTRACT(YEAR FROM age($3::date,m.date_of_birth)) < 20 THEN '15–19'
 WHEN EXTRACT(YEAR FROM age($3::date,m.date_of_birth)) < 25 THEN '20–24'
 WHEN EXTRACT(YEAR FROM age($3::date,m.date_of_birth)) < 30 THEN '25–29'
 WHEN EXTRACT(YEAR FROM age($3::date,m.date_of_birth)) < 35 THEN '30–34'
 WHEN EXTRACT(YEAR FROM age($3::date,m.date_of_birth)) < 40 THEN '35–39'
 WHEN EXTRACT(YEAR FROM age($3::date,m.date_of_birth)) < 45 THEN '40–44'
 WHEN EXTRACT(YEAR FROM age($3::date,m.date_of_birth)) < 50 THEN '45–49'
 ELSE '50+' END),
 ('gender', COALESCE(NULLIF(INITCAP(TRIM(m.gender)),''),'Unknown')),
 ('education', COALESCE(NULLIF(INITCAP(REPLACE(TRIM(m.level_of_education),'_',' ')),''),'Unknown'))
 ) category(dimension,label)
 WHERE registration.unit_id=COALESCE(r.unit_id,e.unit_id)
 GROUP BY category.dimension,category.label
 ) buckets)
 FROM registered_totals r FULL JOIN enrollment_totals e ON e.unit_id=r.unit_id
 ORDER BY COALESCE(r.unit_id,e.unit_id)`, userID, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]DashboardUnit, 0)
	for rows.Next() {
		var item DashboardUnit
		if err := rows.Scan(&item.UnitID, &item.Registered, &item.Enrolled, &item.Active, &item.Users, &item.Premiums, &item.ServiceCosts, &item.Cohort, &item.Retained, &item.Trend, &item.Demographics); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
