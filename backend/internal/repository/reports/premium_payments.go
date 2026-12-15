package reports

import (
	"context"
	"encoding/json"

	"github.com/moh-uganda/cbhi/backend/internal/repository"
)

// PremiumPayments returns a row per covered member and completed payment, or an
// invoice row when no payment was received. Allocation counts the same members
// returned by the report, so household payments are never multiplied by family size.
func PremiumPayments(ctx context.Context, db repository.DBTX, userID int64, start, end string) (json.RawMessage, error) {
	rows, err := db.Query(ctx, repository.AssignedOrganisationHierarchy+`, invoices AS (
 SELECT i.*, s.name AS scheme_name,s.affiliation AS scheme_affiliation,s.level_of_care,s.organisation_unit_id AS unit_id,
 pp.payment_frequency,
 COALESCE((SELECT SUM(pay.payment_amount) FROM premium_payment pay
 WHERE pay.premium_invoice_id=i.id AND pay.payment_status='COMPLETED'
 AND pay.payment_date < $3::date+1),0) AS paid_to_date
 FROM premium_invoice i JOIN policy p ON p.id=i.policy_id AND p.is_current=TRUE
 JOIN scheme s ON s.id=p.scheme_id AND s.is_current=TRUE
 JOIN accessible a ON a.id=s.organisation_unit_id
 LEFT JOIN policy_premium pp ON pp.id=i.policy_premium_id
 WHERE UPPER(i.status) NOT IN ('CANCELLED','VOID')
 ), covered_members AS (
 SELECT DISTINCT i.id AS invoice_id, pm.member_id
 FROM invoices i JOIN policy_member pm ON pm.policy_id=i.policy_id
 AND COALESCE(pm.principal_policy_member_id,pm.id)=i.principal_policy_member_id
 AND pm.is_current=TRUE AND pm.effective_date<=i.billing_period_end
 AND (pm.expiry_date IS NULL OR pm.expiry_date>=i.billing_period_start)
 JOIN member m ON m.id=pm.member_id AND m.is_current=TRUE
 ), covered AS (SELECT invoice_id,member_id,COUNT(*) OVER (PARTITION BY invoice_id) AS household_size FROM covered_members
 ), receipts AS (
 SELECT i.id AS invoice_id,pay.id AS payment_id,pay.payment_date::date AS date,
 pay.payment_amount AS amount,pay.payment_method
 FROM invoices i JOIN premium_payment pay ON pay.premium_invoice_id=i.id
 WHERE pay.payment_status='COMPLETED' AND pay.payment_date >= $2::date AND pay.payment_date < $3::date+1
 UNION ALL
 SELECT i.id,NULL::bigint,i.invoice_date::date,0::numeric,NULL::text FROM invoices i
 WHERE i.invoice_date >= $2::date AND i.invoice_date < $3::date+1 AND i.paid_to_date=0
 ), results AS (
 SELECT i.id AS invoice_id,r.payment_id,m.id AS member_id,jsonb_build_object(
 'invoice_id',i.id,'payment_id',r.payment_id,'member_id',m.id,'member_number',m.number,
 'age',CASE WHEN m.date_of_birth<=$3::date THEN EXTRACT(YEAR FROM age($3::date,m.date_of_birth))::int END,
 'sex',m.gender,'household_id',regexp_replace(COALESCE(m.number,''), '-[^-]+$', ''),
 'household_size',c.household_size,'household_payment',r.amount,
 'premium_paid',r.amount/NULLIF(c.household_size,0),
 'balance',CASE WHEN UPPER(i.status)<>'WAIVED' AND i.paid_to_date>0 AND i.paid_to_date<i.total_amount_payable
 THEN (i.total_amount_payable-i.paid_to_date)/NULLIF(c.household_size,0) END,
 'payment_status',CASE WHEN UPPER(i.status)='WAIVED' OR i.total_amount_payable=0 THEN 'Waived/free'
 WHEN i.paid_to_date>=i.total_amount_payable THEN 'Paid'
 WHEN i.paid_to_date>0 THEN 'Partial'
 WHEN i.due_date<$3::date THEN 'Overdue' ELSE 'Unpaid' END,
 'scheme',i.scheme_name,'unit_id',i.unit_id,
 'group_name',COALESCE((SELECT string_agg(DISTINCT g.group_name,', ' ORDER BY g.group_name)
 FROM group_member gm JOIN "group" g ON g.id=gm.group_id AND g.is_current=TRUE
 WHERE gm.member_id=`+repository.GroupMemberSourceSQL("m.id", "$3::date")+` AND gm.is_current=TRUE AND gm.join_date<=$3::date
 AND (gm.exit_date IS NULL OR gm.exit_date>=$3::date)),''),
 'facility_name',CASE WHEN unit.hierarchy_level=6 THEN unit.org_unit_name ELSE '' END,
 'facility_type',COALESCE(i.level_of_care,''),
 'facility_category',COALESCE(to_jsonb(unit)->>'facility_category',''),
 'bureau',COALESCE(i.scheme_affiliation,''),
 'date',r.date,'cover_start',i.billing_period_start,'cover_end',i.billing_period_end,
 'cover_period',i.payment_frequency,'payment_method',r.payment_method) AS item
 FROM invoices i JOIN covered c ON c.invoice_id=i.id JOIN member m ON m.id=c.member_id
 JOIN receipts r ON r.invoice_id=i.id JOIN organisation_unit_hierrachy unit ON unit.id=i.unit_id
 ) SELECT COALESCE(jsonb_agg(item ORDER BY invoice_id,payment_id,member_id),'[]'::jsonb) FROM results`, userID, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := json.RawMessage(`[]`)
	if rows.Next() {
		if err := rows.Scan(&result); err != nil {
			return nil, err
		}
	}
	return result, rows.Err()
}
