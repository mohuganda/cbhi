package repository

import (
	"context"
	"errors"
	"fmt"
)

var ErrDeleteNotFound = errors.New("record not found or outside your access scope")
var ErrDeleteResource = errors.New("unsupported resource")

// These identifiers and predicates are fixed by the application, never supplied
// as SQL by the caller. Deletes change only the target row's is_current flag.
type deleteTarget struct{ table, key, scope string }

var deleteTargets = map[string]deleteTarget{
	"users":                {`"user"`, "uuid", `EXISTS (SELECT 1 FROM user_organization uo JOIN accessible a ON a.id=uo.organisation_unit_id WHERE uo.user_id=target.id AND uo.status='ACTIVE' AND uo.effective_from<=CURRENT_DATE AND (uo.effective_to IS NULL OR uo.effective_to>=CURRENT_DATE))`},
	"members":              {"member", "id", memberDeleteScope("target.id")},
	"groups":               {`"group"`, "id", "target.organisation_unit_id IN (SELECT id FROM accessible)"},
	"group-types":          {"group_type", "id", "TRUE"},
	"group-members":        {"group_member", "id", memberDeleteScope("target.member_id")},
	"organisations":        {"organization", "id", "TRUE"},
	"organisation-types":   {"organisation_type", "id", "TRUE"},
	"organisation-units":   {"organisation_unit_hierrachy", "id", "target.id IN (SELECT id FROM accessible)"},
	"locations":            {"location", "id", "TRUE"},
	"schemes":              {"scheme", "id", "target.organisation_unit_id IN (SELECT id FROM accessible)"},
	"policies":             {"policy", "id", "target.scheme_id IN (SELECT id FROM scheme WHERE organisation_unit_id IN (SELECT id FROM accessible))"},
	"policy-members":       {"policy_member", "id", memberDeleteScope("target.member_id") + " AND " + policyDeleteScope("target.policy_id")},
	"policy-services":      {"policy_service", "id", policyDeleteScope("target.policy_id")},
	"policy-premiums":      {"policy_premium", "id", policyDeleteScope("target.policy_id")},
	"providers":            {"provider", "id", "target.organisation_unit_id IN (SELECT id FROM accessible)"},
	"provider-services":    {"provider_service", "id", "target.provider_id IN (SELECT id FROM provider WHERE organisation_unit_id IN (SELECT id FROM accessible))"},
	"services":             {"service", "id", "TRUE"},
	"encounters":           {"service_encounter", "id", "target.policy_member_id IN (SELECT pm.id FROM policy_member pm WHERE " + memberDeleteScope("pm.member_id") + ")"},
	"service-utilizations": {"service_utilization", "id", "target.encounter_id IN (SELECT e.id FROM service_encounter e JOIN policy_member pm ON pm.id=e.policy_member_id WHERE " + memberDeleteScope("pm.member_id") + ")"},
	"roles":                {"role", "id", "TRUE"},
	"relationship-types":   {"relationship_type", "id", "TRUE"},
}

func memberDeleteScope(memberID string) string {
	return `EXISTS (SELECT 1 FROM policy_member membership JOIN policy p ON p.id=membership.policy_id JOIN scheme s ON s.id=p.scheme_id WHERE membership.member_id=` + memberID + ` AND p.is_current=TRUE AND s.is_current=TRUE AND membership.is_current=TRUE AND LOWER(membership.status)='active' AND s.organisation_unit_id IN (SELECT id FROM accessible))`
}
func policyDeleteScope(policyID string) string {
	return policyID + ` IN (SELECT p.id FROM policy p JOIN scheme s ON s.id=p.scheme_id WHERE s.organisation_unit_id IN (SELECT id FROM accessible))`
}

type SoftDeleteRepository struct{ db DBTX }

func NewSoftDeleteRepository(db DBTX) *SoftDeleteRepository { return &SoftDeleteRepository{db: db} }
func (r *SoftDeleteRepository) Delete(ctx context.Context, resource string, key any, userID int64) error {
	target, ok := deleteTargets[resource]
	if !ok {
		return ErrDeleteResource
	}
	scope := AccessibleOrganisationUnits
	// Scheme and provider management use direct organisation assignments.
	if resource == "schemes" || resource == "providers" || resource == "provider-services" {
		scope = schemeOrganisationUnits
	}
	query := scope + fmt.Sprintf("UPDATE %s AS target SET is_current=FALSE WHERE target.%s=$2 AND target.is_current=TRUE AND (%s)", target.table, target.key, target.scope)
	if resource == "users" {
		return r.deleteUser(ctx, query, userID, key)
	}
	tag, err := r.db.Exec(ctx, query, userID, key)
	if err != nil {
		return fmt.Errorf("soft delete %s: %w", resource, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDeleteNotFound
	}
	return nil
}

// deleteUser deletes a user, guarded against removing the last administrator.
func (r *SoftDeleteRepository) deleteUser(ctx context.Context, query string, userID int64, key any) error {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return errors.New("soft delete users: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin user delete: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	checkAdministrators, err := guardAdministrators(ctx, tx)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, query, userID, key)
	if err != nil {
		return fmt.Errorf("soft delete users: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDeleteNotFound
	}
	if err := checkAdministrators(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
