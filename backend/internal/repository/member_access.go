package repository

import "context"

// Unenrolled registrations inherit the creator's active organisation scope.
// Once enrolled, access is determined exclusively by the enrollment's scheme.
const memberAffiliation = `JOIN LATERAL (
 SELECT s.name AS scheme_name, unit.org_unit_name AS organisation_name, 0 AS priority, pm.id AS source_id
 FROM policy_member pm
 JOIN policy p ON p.id=pm.policy_id AND p.is_current=TRUE
 JOIN scheme s ON s.id=p.scheme_id AND s.is_current=TRUE
 JOIN organisation_unit_hierrachy unit ON unit.id=s.organisation_unit_id
 JOIN accessible ON accessible.id=unit.id
 WHERE pm.is_current=TRUE AND pm.member_id=member.id AND LOWER(pm.status)='active'
 UNION ALL
 SELECT '' AS scheme_name, unit.org_unit_name AS organisation_name, 1 AS priority, unit.id AS source_id
 FROM "user" creator
 JOIN user_organization membership ON membership.user_id=creator.id
 JOIN organisation_unit_hierrachy unit ON unit.id=membership.organisation_unit_id
 JOIN accessible ON accessible.id=unit.id
 WHERE creator.username=member.created_by AND creator.is_current=TRUE
 AND membership.status='ACTIVE' AND membership.effective_from<=CURRENT_DATE
 AND (membership.effective_to IS NULL OR membership.effective_to>=CURRENT_DATE)
 AND NOT EXISTS (SELECT 1 FROM policy_member enrollment WHERE enrollment.member_id=member.id AND enrollment.is_current=TRUE)
 ORDER BY priority, source_id DESC LIMIT 1
 ) affiliation ON TRUE `

// CanAccessMember matches the current-member and organisation scope of Search.
// A lookup supplies either a numeric ID or a member number, never a caller's user ID.
func (r *MemberRepository) CanAccessMember(ctx context.Context, userID, memberID int64, memberNumber string) (bool, error) {
	var allowed bool
	err := r.db.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT EXISTS (
 SELECT 1 FROM member `+memberAffiliation+`
 WHERE member.is_current=TRUE
 AND (( $2::bigint > 0 AND member.id=$2) OR ($2::bigint=0 AND $3::text<>'' AND member.number=$3))
 )`, userID, memberID, memberNumber).Scan(&allowed)
	return allowed, err
}

// CanAccessEncounter reports whether the user may act on a current encounter.
// Encounters are scoped through their member, exactly like member routes:
// the user must be able to access the member the encounter's enrolment
// belongs to.
func (r *MemberRepository) CanAccessEncounter(ctx context.Context, userID, encounterID int64) (bool, error) {
	var allowed bool
	err := r.db.QueryRow(ctx, AssignedOrganisationHierarchy+`SELECT EXISTS (
 SELECT 1 FROM service_encounter encounter
 JOIN policy_member enrolment ON enrolment.id=encounter.policy_member_id
 JOIN member ON member.id=enrolment.member_id `+memberAffiliation+`
 WHERE encounter.is_current=TRUE AND encounter.id=$2 AND member.is_current=TRUE
 )`, userID, encounterID).Scan(&allowed)
	return allowed, err
}
