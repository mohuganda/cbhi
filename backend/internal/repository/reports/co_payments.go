package reports

import (
	"context"
	"encoding/json"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// CoPayments reports recorded member charges, not confirmed payment receipts.
func CoPayments(ctx context.Context, db repository.DBTX, userID int64, start, end string) (json.RawMessage, error) {
	rows, err := db.Query(ctx, repository.AccessibleOrganisationUnits+`, result AS (
 SELECT u.id, u.service_date, jsonb_build_object(
 'id',u.id,'member_id',m.id,'household_id',s.scheme_code||'-'||lpad(COALESCE(pm.principal_policy_member_id,pm.id)::text,6,'0'),'member_number',m.number,'sex',COALESCE(m.gender,''),
 'age',CASE WHEN m.date_of_birth<=u.service_date THEN EXTRACT(YEAR FROM age(u.service_date,m.date_of_birth))::int ELSE NULL END,
 'scheme',s.name,'unit_id',facility.id,'facility_name',facility.org_unit_name,
 'group_name',COALESCE((SELECT string_agg(DISTINCT g.group_name,', ' ORDER BY g.group_name)
 FROM group_member gm JOIN "group" g ON g.id=gm.group_id AND g.is_current=TRUE
 WHERE gm.member_id=m.id AND gm.is_current=TRUE AND gm.join_date<=u.service_date
 AND (gm.exit_date IS NULL OR gm.exit_date>=u.service_date)),''),
 'date',u.service_date::date,'co_payment',COALESCE(u.member_amount,0),
 'facility_type',COALESCE(to_jsonb(facility)->>'facility_type',''),
 'facility_category',COALESCE(to_jsonb(facility)->>'facility_category',''),
 'bureau',COALESCE(to_jsonb(facility)->>'affiliated_bureau',''),
 'cover_period',premium.payment_frequency,'payment_method',NULL,
 'service_type',CASE UPPER(e.encounter_type) WHEN 'OUTPATIENT' THEN 'OPD' WHEN 'INPATIENT' THEN 'IPD' ELSE e.encounter_type END
 ) AS item
 FROM service_utilization u
 JOIN service_encounter e ON e.id=u.encounter_id
 JOIN policy_member pm ON pm.id=e.policy_member_id
 JOIN member m ON m.id=pm.member_id
 JOIN policy p ON p.id=pm.policy_id
 JOIN scheme s ON s.id=p.scheme_id
 JOIN provider provider ON provider.id=e.provider_id
 JOIN organisation_unit_hierrachy facility ON facility.id=provider.organisation_unit_id
 JOIN accessible a ON a.id=facility.id
 LEFT JOIN LATERAL (SELECT pp.payment_frequency FROM premium_invoice i
 LEFT JOIN policy_premium pp ON pp.id=i.policy_premium_id
 WHERE i.policy_id=pm.policy_id
 AND i.principal_policy_member_id=COALESCE(pm.principal_policy_member_id,pm.id)
 AND u.service_date::date BETWEEN i.billing_period_start AND i.billing_period_end
 AND UPPER(i.status) NOT IN ('CANCELLED','VOID')
 ORDER BY i.billing_period_start DESC,i.id DESC LIMIT 1) premium ON TRUE
 WHERE u.is_current=TRUE AND e.is_current=TRUE AND e.status='COMPLETED'
 AND u.status<>'CANCELLED' AND u.service_date >= $2::date AND u.service_date < $3::date+1
 ) SELECT COALESCE(jsonb_agg(item ORDER BY service_date DESC,id DESC),'[]'::jsonb) FROM result`, userID, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result json.RawMessage
	if rows.Next() {
		if err := rows.Scan(&result); err != nil {
			return nil, err
		}
	}
	return result, rows.Err()
}
