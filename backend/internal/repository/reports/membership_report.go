package reports

import (
	"context"
	"encoding/json"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// MembershipReport includes every current enrollment in the user's hierarchy,
// including inactive and expired enrollments. Unenrolled registrations use their creator's scope.
func MembershipReport(ctx context.Context, db repository.DBTX, userID int64) (json.RawMessage, error) {
	rows, err := db.Query(ctx, repository.AssignedOrganisationHierarchy+`, report AS (
 SELECT m.*, affiliation.unit_id, affiliation.scheme_name, affiliation.scheme_affiliation, affiliation.level_of_care,
 affiliation.enrollment_id, affiliation.enrollment_date,
 affiliation.enrollment_status, affiliation.expiry_date, affiliation.policy_status,
 affiliation.policy_start, affiliation.policy_end
 FROM member m JOIN LATERAL (
 SELECT s.organisation_unit_id AS unit_id, s.name AS scheme_name, s.affiliation AS scheme_affiliation, s.level_of_care,
 pm.id AS enrollment_id,
 pm.effective_date AS enrollment_date, pm.status AS enrollment_status, pm.expiry_date,
 p.status AS policy_status,p.effective_date AS policy_start,p.expiry_date AS policy_end
 FROM policy_member pm JOIN policy p ON p.id=pm.policy_id AND p.is_current=TRUE
 JOIN scheme s ON s.id=p.scheme_id AND s.is_current=TRUE
 JOIN accessible a ON a.id=s.organisation_unit_id
 WHERE pm.member_id=m.id AND pm.is_current=TRUE
 UNION ALL
 SELECT membership.organisation_unit_id,'',NULL::text,NULL::text,NULL::bigint,NULL::date,NULL::text,NULL::date,NULL::text,NULL::date,NULL::date
 FROM "user" creator JOIN user_organization membership ON membership.user_id=creator.id
 JOIN accessible a ON a.id=membership.organisation_unit_id
 WHERE creator.username=m.created_by AND creator.is_current=TRUE
 AND membership.status='ACTIVE' AND membership.effective_from<=CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to>=CURRENT_DATE)
 AND NOT EXISTS(SELECT 1 FROM policy_member pm WHERE pm.member_id=m.id AND pm.is_current=TRUE)

 ) affiliation ON TRUE WHERE m.is_current=TRUE
 ), result AS (
 SELECT DISTINCT r.id,r.enrollment_id,jsonb_build_object(
 'member_id',r.id,'member_number',r.number,'member_name',concat_ws(' ',r.first_name,r.last_name),
 'unit_id',r.unit_id,'status',CASE
 WHEN r.deceased OR LOWER(r.status)='deceased' THEN 'Deceased'
 WHEN LOWER(replace(r.status,' ','_')) IN ('pending','pending_approval') OR LOWER(replace(r.enrollment_status,' ','_')) IN ('pending','pending_approval') THEN 'Pending approval'
 WHEN r.expiry_date<CURRENT_DATE OR r.policy_end<CURRENT_DATE OR LOWER(r.status)='expired' OR LOWER(r.enrollment_status)='expired' THEN 'Expired'
 WHEN LOWER(r.status)='active' AND LOWER(r.enrollment_status)='active' AND LOWER(r.policy_status)='active' AND r.enrollment_date<=CURRENT_DATE AND r.policy_start<=CURRENT_DATE THEN 'Active'
 WHEN r.enrollment_id IS NULL AND LOWER(r.status) IN ('pending','pending_approval') THEN 'Pending approval'
 ELSE 'Inactive' END,
 'enrollment_date',r.enrollment_date,'sex',COALESCE(r.gender,''),
 'age',CASE WHEN r.date_of_birth<=CURRENT_DATE THEN EXTRACT(YEAR FROM age(CURRENT_DATE,r.date_of_birth))::int ELSE NULL END,
 'group_name',COALESCE((SELECT string_agg(DISTINCT g.group_name,', ' ORDER BY g.group_name) FROM group_member gm JOIN "group" g ON g.id=gm.group_id AND g.is_current=TRUE WHERE gm.member_id=`+repository.GroupMemberSourceSQL("r.id", "CURRENT_DATE")+` AND gm.is_current=TRUE AND gm.join_date<=CURRENT_DATE AND (gm.exit_date IS NULL OR gm.exit_date>=CURRENT_DATE)),''),
 'household_id',CASE WHEN r.enrollment_id IS NOT NULL THEN regexp_replace(COALESCE(r.number,''), '-[^-]+$', '') ELSE '' END,
 'scheme',r.scheme_name,'facility_name',CASE WHEN unit.hierarchy_level=6 THEN unit.org_unit_name ELSE '' END,
 'facility_category',COALESCE(to_jsonb(unit)->>'facility_category',''),
 'facility_type',COALESCE(r.level_of_care,''),
 'bureau',COALESCE(r.scheme_affiliation,'')) AS item
 FROM report r JOIN organisation_unit_hierrachy unit ON unit.id=r.unit_id
 ) SELECT COALESCE(jsonb_agg(item ORDER BY id,enrollment_id),'[]'::jsonb) FROM result`, userID)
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
