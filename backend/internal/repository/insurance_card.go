package repository

import (
	"context"
	"fmt"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

// InsuranceCard uses the same organisation hierarchy as the member listing.
func (r *MemberRepository) InsuranceCard(ctx context.Context, userID, memberID, policyID int64) (*model.InsuranceCard, error) {
	card := &model.InsuranceCard{}
	err := r.db.QueryRow(ctx, AccessibleOrganisationUnits+`
 SELECT insured.number, CONCAT_WS(' ',insured.first_name,insured.last_name),
 CONCAT_WS(' ',principal.first_name,principal.last_name), scheme.name, policy.name,
 enrollment.effective_date, LEAST(enrollment.expiry_date,policy.expiry_date)
 FROM policy_member enrollment
 JOIN member insured ON insured.id=enrollment.member_id
 JOIN policy ON policy.id=enrollment.policy_id
 JOIN scheme ON scheme.id=policy.scheme_id
 JOIN accessible ON accessible.id=scheme.organisation_unit_id
 JOIN policy_member principal_enrollment ON principal_enrollment.id=
 CASE WHEN enrollment.is_principal THEN enrollment.id ELSE enrollment.principal_policy_member_id END
 AND principal_enrollment.policy_id=enrollment.policy_id AND principal_enrollment.is_principal
 JOIN member principal ON principal.id=principal_enrollment.member_id
 WHERE insured.is_current=TRUE AND principal.is_current=TRUE AND enrollment.is_current=TRUE AND principal_enrollment.is_current=TRUE AND scheme.is_current=TRUE AND insured.id=$2 AND ($3::bigint=0 OR policy.id=$3)
 AND COALESCE(insured.number,'')<>'' AND LOWER(insured.status)='active'
 AND LOWER(enrollment.status)='active' AND enrollment.effective_date<=CURRENT_DATE
 AND (enrollment.expiry_date IS NULL OR enrollment.expiry_date>=CURRENT_DATE)
 AND LOWER(principal_enrollment.status)='active' AND principal_enrollment.effective_date<=CURRENT_DATE
 AND (principal_enrollment.expiry_date IS NULL OR principal_enrollment.expiry_date>=CURRENT_DATE)
 AND LOWER(principal.status)='active' AND policy.is_current=TRUE AND LOWER(policy.status)='active'
 AND policy.effective_date<=CURRENT_DATE AND (policy.expiry_date IS NULL OR policy.expiry_date>=CURRENT_DATE)
 AND LOWER(scheme.status)='active' AND scheme.is_active
 ORDER BY enrollment.effective_date DESC,enrollment.id DESC LIMIT 1`, userID, memberID, policyID).Scan(
		&card.MemberNumber, &card.InsuredName, &card.PrincipalName, &card.SchemeName, &card.PackageName, &card.EffectiveDate, &card.ExpiryDate)
	if err != nil {
		return nil, fmt.Errorf("load insurance card: %w", err)
	}
	return card, nil
}
